package erroranalysis

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"
)

// funcErrors returns the domain error constructors fn can return, analyzed
// under the given call-site bindings.
func (a *analyzer) funcErrors(fn *types.Func, b bindings, depth int) codeSet {
	if fn == nil || depth > maxDepth {
		return nil
	}
	fn = fn.Origin()

	if code, ok := a.errorConstructor(fn); ok {
		return codeSet{code: struct{}{}}
	}

	info := a.funcs[fn]
	if info == nil {
		// No body in the analyzed module: standard library, generated code, or
		// an interface method that dispatch failed to resolve. Opaque.
		return nil
	}

	key := fn.FullName() + "#" + b.key()
	if cached, ok := a.cache[key]; ok {
		return cached
	}
	if a.active[key] {
		// Recursive call: contribute nothing this time round. The caller's
		// fixpoint picks up whatever the base case produces.
		a.cycleHits[key] = true
		return nil
	}
	a.active[key] = true
	defer delete(a.active, key)

	// Collect which active functions this walk bottomed out on, so the result
	// is only cached when it is not under-approximated. Direct recursion is
	// exact — f's set is the least fixpoint of its own non-recursive
	// contributions, which is what contributing nil computes — but mutual
	// recursion is not: while A is active, B's call to A contributes nothing,
	// so B's result is missing A's own errors. Caching that truncated set would
	// hand it to every later caller of B, permanently.
	outerHits := a.cycleHits
	a.cycleHits = map[string]bool{}

	f := newFrame(a, info, depth)
	for v, bd := range b {
		if len(bd.types) > 0 {
			f.env[v] = bd.types
		}
		if len(bd.codes) > 0 {
			f.varSet(v).union(bd.codes)
		}
		if len(bd.fields) > 0 {
			f.fieldEnv[v] = bd.fields
		}
		if bd.konst != nil && keepsConstant(info, v, bd.konst) {
			f.constEnv[v] = bd.konst
		}
	}

	sig, _ := fn.Type().(*types.Signature)
	for range maxIterations {
		if !f.walkStmts(info.decl.Body.List, sig, f.out) {
			break
		}
	}

	hits := a.cycleHits
	delete(hits, key)
	if len(hits) == 0 {
		a.cache[key] = f.out
	}
	// A cycle this frame did not close still constrains its callers, so the
	// hits travel up until the frame that opened the cycle absorbs them.
	for hit := range hits {
		outerHits[hit] = true
	}
	a.cycleHits = outerHits

	return f.out
}

// errorConstructor reports whether fn is a domain ErrXxx constructor and, if
// so, the reference the generator indexes it by.
func (a *analyzer) errorConstructor(fn *types.Func) (string, bool) {
	if fn.Pkg() == nil || fn.Pkg().Path() != a.cfg.DomainPkgPath {
		return "", false
	}
	sig, _ := fn.Type().(*types.Signature)
	if sig == nil || sig.Recv() != nil {
		return "", false
	}
	if len(fn.Name()) < 4 || fn.Name()[:3] != "Err" {
		return "", false
	}
	if sig.Results().Len() == 0 || !implementsError(sig.Results().At(0).Type()) {
		return "", false
	}
	return "domain." + fn.Name(), true
}

// isErrorBuilder reports whether fn is one of the domain.Error fluent methods
// (WithMessage, WithParent, ...) — those pass their receiver's code through.
func (a *analyzer) isErrorBuilder(fn *types.Func) bool {
	sig, _ := fn.Type().(*types.Signature)
	if sig == nil || sig.Recv() == nil {
		return false
	}
	named, ok := deref(sig.Recv().Type()).(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Pkg().Path() == a.cfg.DomainPkgPath && named.Obj().Name() == "Error"
}

// ---- Frame ------------------------------------------------------------------

// frame is the intra-procedural state for one function body: which concrete
// types each interface-typed variable may hold, which error codes each
// error-typed variable may carry, and what reaches a return.
type frame struct {
	a     *analyzer
	info  *funcInfo
	depth int

	env  map[*types.Var][]types.Type
	vars map[*types.Var]codeSet
	// fieldEnv holds, per struct-typed variable, the codes reachable through
	// each of its func-typed fields, as resolved by the call site.
	fieldEnv map[*types.Var]map[string]codeSet
	// constEnv holds the constant a parameter was called with, used to decide
	// comparisons against it without walking the branch that cannot run.
	constEnv map[*types.Var]constant.Value
	out      codeSet
}

func newFrame(a *analyzer, info *funcInfo, depth int) *frame {
	return &frame{
		a:        a,
		info:     info,
		depth:    depth,
		env:      map[*types.Var][]types.Type{},
		vars:     map[*types.Var]codeSet{},
		fieldEnv: map[*types.Var]map[string]codeSet{},
		constEnv: map[*types.Var]constant.Value{},
		out:      codeSet{},
	}
}

// nested shares env and vars with its parent so a closure sees the variables it
// captures, but collects its own returns.
func (f *frame) nested() *frame {
	return &frame{
		a:        f.a,
		info:     f.info,
		depth:    f.depth + 1,
		env:      f.env,
		vars:     f.vars,
		fieldEnv: f.fieldEnv,
		constEnv: f.constEnv,
		out:      codeSet{},
	}
}

func (f *frame) info_() *types.Info { return f.info.pkg.TypesInfo }

func (f *frame) varSet(v *types.Var) codeSet {
	if f.vars[v] == nil {
		f.vars[v] = codeSet{}
	}
	return f.vars[v]
}

func (f *frame) object(e ast.Expr) *types.Var {
	ident, ok := unparen(e).(*ast.Ident)
	if !ok {
		return nil
	}
	obj := f.info_().Uses[ident]
	if obj == nil {
		obj = f.info_().Defs[ident]
	}
	v, _ := obj.(*types.Var)
	return v
}

// ---- Statements -------------------------------------------------------------

func (f *frame) walkStmts(list []ast.Stmt, sig *types.Signature, out codeSet) bool {
	changed := false
	// A guard narrows the statements after it in this list only: a code set
	// is one per variable, and other paths still reach their returns.
	var caught []caughtError
	defer func() {
		for _, c := range caught {
			f.varSet(c.target).add(c.code)
		}
	}()
	for i, stmt := range list {
		if f.walkStmt(stmt, sig, out) {
			changed = true
		}
		caught = append(caught, f.narrow(stmt, list[i+1:])...)
		// What follows a statement that always leaves the function cannot
		// run: a guard on a pinned parameter rules out the rest of the body.
		if f.leaves(stmt) {
			break
		}
	}
	return changed
}

// caughtError is a code a guard took off a variable.
type caughtError struct {
	target *types.Var
	code   string
}

// narrow applies the guard "if errors.Is(err, domain.ErrX()) { return ... }":
// what follows it cannot hold ErrX, so the code is taken off err. It returns
// what it took, for the caller to put back. A variable that may be written out
// of statement order keeps its codes: see [frame.writtenOutOfOrder].
func (f *frame) narrow(stmt ast.Stmt, rest []ast.Stmt) []caughtError {
	guard, ok := stmt.(*ast.IfStmt)
	if !ok || guard.Else != nil || !f.leaves(guard.Body) {
		return nil
	}
	var taken []caughtError
	for _, c := range f.caughtBy(guard.Cond) {
		if _, held := f.vars[c.target][c.code]; held && !f.writtenOutOfOrder(c.target, rest) {
			delete(f.vars[c.target], c.code)
			taken = append(taken, c)
		}
	}
	return taken
}

// writtenOutOfOrder reports whether v can receive a new value that the walk,
// going through the statements once in order, would not carry to a read: a loop
// among rest writes it, for a read earlier in the next round, or a closure of
// the function does, whenever it is called.
func (f *frame) writtenOutOfOrder(v *types.Var, rest []ast.Stmt) bool {
	written := false
	find := func(root ast.Node) {
		ast.Inspect(root, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.ForStmt, *ast.RangeStmt:
				written = written || f.writes(n, v)
			case *ast.FuncLit:
				written = written || f.writes(n, v)
			}
			return !written
		})
	}
	for _, stmt := range rest {
		find(stmt)
	}
	if f.info.decl != nil {
		ast.Inspect(f.info.decl.Body, func(n ast.Node) bool {
			if lit, ok := n.(*ast.FuncLit); ok {
				written = written || f.writes(lit, v)
			}
			return !written
		})
	}
	return written
}

// writes reports whether anything under root assigns v or takes its address.
func (f *frame) writes(root ast.Node, v *types.Var) bool {
	found := false
	ast.Inspect(root, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				found = found || f.object(lhs) == v
			}
		case *ast.RangeStmt:
			found = found || (n.Key != nil && f.object(n.Key) == v) || (n.Value != nil && f.object(n.Value) == v)
		case *ast.UnaryExpr:
			found = found || (n.Op == token.AND && f.object(n.X) == v)
		}
		return !found
	})
	return found
}

// caughtBy lists what a condition is true for: an errors.Is test, or several
// joined by ||. Any other term only makes the condition true more often, so it
// takes nothing from the rest. A target built with an argument that is not a
// constant may carry a parent, which [domain.Error.Is] compares too, so it
// catches only some errors of its code and counts for nothing.
func (f *frame) caughtBy(cond ast.Expr) []caughtError {
	if bin, ok := unparen(cond).(*ast.BinaryExpr); ok && bin.Op == token.LOR {
		return append(f.caughtBy(bin.X), f.caughtBy(bin.Y)...)
	}
	call, ok := unparen(cond).(*ast.CallExpr)
	if !ok || len(call.Args) != 2 {
		return nil
	}
	if fn, _ := f.callee(call); fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "errors" || fn.Name() != "Is" {
		return nil
	}
	target := f.object(call.Args[0])
	sentinel, ok := unparen(call.Args[1]).(*ast.CallExpr)
	if target == nil || !ok {
		return nil
	}
	constructor, _ := f.callee(sentinel)
	if constructor == nil {
		return nil
	}
	code, ok := f.a.errorConstructor(constructor)
	if !ok || f.a.setsOwnCause(constructor) {
		return nil
	}
	for _, arg := range sentinel.Args {
		if tv := f.info_().Types[arg]; tv.Value == nil && !tv.IsNil() {
			return nil
		}
	}
	return []caughtError{{target: target, code: code}}
}

// setsOwnCause reports whether the constructor makes its errors a cause of its
// own: a sentinel built by it matches by that cause too, so it does not catch
// the code. Only nil or a parameter handed to newError is no own cause; setting
// Parent any other way counts as one, and so does a constructor that does not
// call newError, since what it sets cannot be told.
func (a *analyzer) setsOwnCause(constructor *types.Func) bool {
	info := a.funcs[constructor.Origin()]
	if info == nil {
		return true
	}
	typeInfo := info.pkg.TypesInfo
	params := map[types.Object]bool{}
	if sig, ok := constructor.Origin().Type().(*types.Signature); ok {
		for v := range sig.Params().Variables() {
			params[v] = true
		}
	}
	own, made := false, false
	ast.Inspect(info.decl.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			switch fun := ast.Unparen(n.Fun).(type) {
			case *ast.Ident:
				if fun.Name == "newError" && len(n.Args) > 0 {
					made = true
					cause := ast.Unparen(n.Args[len(n.Args)-1])
					ident, ok := cause.(*ast.Ident)
					if !typeInfo.Types[cause].IsNil() && (!ok || !params[typeInfo.Uses[ident]]) {
						own = true
					}
				}
			case *ast.SelectorExpr:
				if fun.Sel.Name == "WithParent" {
					own = true
				}
			}
		case *ast.KeyValueExpr:
			if key, ok := n.Key.(*ast.Ident); ok && key.Name == "Parent" {
				own = true
			}
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				if field, ok := lhs.(*ast.SelectorExpr); ok && field.Sel.Name == "Parent" {
					own = true
				}
			}
		}
		return true
	})
	return own || !made
}

// leaves reports whether stmt always returns from the function, under the
// constants the call site bound. It knows returns, blocks and if statements;
// anything else is taken to fall through, which only keeps more codes.
func (f *frame) leaves(stmt ast.Stmt) bool {
	switch s := stmt.(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.BlockStmt:
		return slices.ContainsFunc(s.List, f.leaves)
	case *ast.IfStmt:
		switch f.condValue(s.Cond) {
		case condTrue:
			return f.leaves(s.Body)
		case condFalse:
			return f.leaves(s.Else)
		default:
			return f.leaves(s.Body) && f.leaves(s.Else)
		}
	}
	return false
}

func (f *frame) walkStmt(stmt ast.Stmt, sig *types.Signature, out codeSet) bool {
	changed := false
	mark := func(c bool) {
		if c {
			changed = true
		}
	}

	switch s := stmt.(type) {
	case nil:
		return false

	case *ast.AssignStmt:
		mark(f.assign(s))

	case *ast.ReturnStmt:
		mark(f.ret(s, sig, out))

	case *ast.ExprStmt:
		// Not assigned anywhere, so it cannot reach a return — but a func
		// literal argument still needs analyzing for its own returns to be
		// attributed to whatever the call does with them.
		if call, ok := unparen(s.X).(*ast.CallExpr); ok {
			f.callErrors(call)
		}
		mark(f.bindAsTargets(s.X))

	case *ast.DeclStmt:
		// var err error = ... — rare in this codebase; handled if it appears.
		if gen, ok := s.Decl.(*ast.GenDecl); ok {
			for _, spec := range gen.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, name := range vs.Names {
					if i < len(vs.Values) {
						mark(f.bind(name, vs.Values[i]))
					}
				}
			}
		}

	case *ast.BlockStmt:
		mark(f.walkStmts(s.List, sig, out))

	case *ast.IfStmt:
		mark(f.walkStmt(s.Init, sig, out))
		mark(f.bindAsTargets(s.Cond))
		// A guard that branches on a mode parameter the call site pinned to a
		// constant only reaches one side. Walking both would credit this
		// operation with the errors of every other caller's mode.
		switch f.condValue(s.Cond) {
		case condTrue:
			mark(f.walkStmt(s.Body, sig, out))
		case condFalse:
			mark(f.walkStmt(s.Else, sig, out))
		default:
			mark(f.walkStmt(s.Body, sig, out))
			mark(f.walkStmt(s.Else, sig, out))
		}

	case *ast.ForStmt:
		mark(f.walkStmt(s.Init, sig, out))
		mark(f.walkStmt(s.Post, sig, out))
		mark(f.walkStmt(s.Body, sig, out))

	case *ast.RangeStmt:
		mark(f.rangeBind(s))
		mark(f.walkStmt(s.Body, sig, out))

	case *ast.SwitchStmt:
		mark(f.walkStmt(s.Init, sig, out))
		mark(f.bindAsTargets(s.Tag))
		mark(f.walkStmt(s.Body, sig, out))

	case *ast.TypeSwitchStmt:
		mark(f.walkStmt(s.Init, sig, out))
		mark(f.walkStmt(s.Assign, sig, out))
		mark(f.walkStmt(s.Body, sig, out))

	case *ast.SelectStmt:
		mark(f.walkStmt(s.Body, sig, out))

	case *ast.CaseClause:
		mark(f.walkStmts(s.Body, sig, out))

	case *ast.CommClause:
		mark(f.walkStmt(s.Comm, sig, out))
		mark(f.walkStmts(s.Body, sig, out))

	case *ast.LabeledStmt:
		mark(f.walkStmt(s.Stmt, sig, out))

	case *ast.DeferStmt:
		f.callErrors(s.Call)

	case *ast.GoStmt:
		f.callErrors(s.Call)
	}

	return changed
}

// assign propagates both concrete types and error codes across an assignment.
func (f *frame) assign(s *ast.AssignStmt) bool {
	changed := false

	// ok := errors.As(err, &de) binds through the argument, not the result, so
	// it is handled before anything looks at the left-hand side.
	for _, rhs := range s.Rhs {
		changed = f.bindAsTargets(rhs) || changed
	}

	// errors.AsType[T](err) hands the underlying error to its target. Without
	// this the transaction-unwrap idiom
	//   if de, ok := errors.AsType[domain.Error](err); ok { return de }
	// would drop every error raised inside the transaction.
	if len(s.Rhs) == 1 {
		if call, ok := unparen(s.Rhs[0]).(*ast.CallExpr); ok {
			if src, ok := f.errorUnwrapSource(call); ok && len(s.Lhs) > 0 {
				if v := f.object(s.Lhs[0]); v != nil {
					changed = f.varSet(v).union(f.evalErr(src)) || changed
				}
				return changed
			}
		}
	}

	if len(s.Rhs) == 1 && len(s.Lhs) > 1 {
		// x, err := f() — spread the call's error set over error-typed results.
		call, ok := unparen(s.Rhs[0]).(*ast.CallExpr)
		if !ok {
			return changed
		}
		codes := f.callErrors(call)
		for i, lhs := range s.Lhs {
			if !f.resultImplementsError(call, i) {
				changed = f.bind(lhs, nil) || changed
				continue
			}
			if v := f.object(lhs); v != nil {
				changed = f.varSet(v).union(codes) || changed
			}
		}
		return changed
	}

	for i, lhs := range s.Lhs {
		if i < len(s.Rhs) {
			changed = f.bind(lhs, s.Rhs[i]) || changed
		}
	}
	return changed
}

// bind records what rhs tells us about lhs: its error codes, and — when lhs is
// interface-typed but rhs is not — the concrete type it now holds.
func (f *frame) bind(lhs ast.Expr, rhs ast.Expr) bool {
	v := f.object(lhs)
	if v == nil || rhs == nil {
		return false
	}

	changed := false
	if implementsError(f.info_().TypeOf(lhs)) {
		changed = f.varSet(v).union(f.evalErr(rhs)) || changed
	}

	if isInterface(v.Type()) {
		for _, t := range f.concreteTypesOf(rhs) {
			if !containsType(f.env[v], t) {
				f.env[v] = append(f.env[v], t)
				changed = true
			}
		}
	}
	return changed
}

// rangeBind carries a binding from the ranged-over slice to the loop variable,
// so a variadic []UserAction bound to [*CreateUserAction] still resolves inside
// "for _, action := range actions".
func (f *frame) rangeBind(s *ast.RangeStmt) bool {
	if s.Value == nil {
		return false
	}
	src := f.object(s.X)
	dst := f.object(s.Value)
	if src == nil || dst == nil {
		return false
	}

	changed := false
	for _, t := range f.env[src] {
		if !containsType(f.env[dst], t) {
			f.env[dst] = append(f.env[dst], t)
			changed = true
		}
	}
	if implementsError(f.info_().TypeOf(s.Value)) {
		changed = f.varSet(dst).union(f.vars[src]) || changed
	}
	return changed
}

// ret adds whatever reaches an error-typed result position.
func (f *frame) ret(s *ast.ReturnStmt, sig *types.Signature, out codeSet) bool {
	if sig == nil {
		return false
	}
	results := sig.Results()

	// Naked return: the named error result carries the value.
	if len(s.Results) == 0 {
		changed := false
		for v := range results.Variables() {
			if v.Name() != "" && implementsError(v.Type()) {
				changed = out.union(f.vars[v]) || changed
			}
		}
		return changed
	}

	// return f() where f is multi-valued.
	if len(s.Results) == 1 && results.Len() > 1 {
		if call, ok := unparen(s.Results[0]).(*ast.CallExpr); ok {
			return out.union(f.callErrors(call))
		}
	}

	changed := false
	for i, expr := range s.Results {
		if i >= results.Len() || !implementsError(results.At(i).Type()) {
			continue
		}
		changed = out.union(f.evalErr(expr)) || changed
	}
	return changed
}

// ---- Expressions ------------------------------------------------------------

// evalErr returns the error codes the expression may evaluate to.
func (f *frame) evalErr(expr ast.Expr) codeSet {
	switch e := unparen(expr).(type) {
	case nil:
		return nil

	case *ast.Ident:
		if e.Name == "nil" {
			return nil
		}
		if v := f.object(e); v != nil {
			return f.vars[v]
		}

	case *ast.CallExpr:
		return f.callErrors(e)

	case *ast.TypeAssertExpr:
		return f.evalErr(e.X)

	case *ast.SelectorExpr:
		// A field or package-level var holding an error; opaque, but a local
		// captured by name still resolves through Uses.
		if v := f.object(e.Sel); v != nil {
			return f.vars[v]
		}
	}
	return nil
}

// callErrors returns the error codes a call expression can produce.
func (f *frame) callErrors(call *ast.CallExpr) codeSet {
	codes := codeSet{}

	// A func literal passed as an argument is invoked by the callee, so its
	// returns belong to this call. This is what makes the errors raised inside
	// a Transaction(ctx, func(...) error {...}) callback visible.
	for _, arg := range call.Args {
		if lit, ok := unparen(arg).(*ast.FuncLit); ok {
			codes.union(f.funcLitErrors(lit))
		}
	}

	fn, recv := f.callee(call)
	if fn == nil {
		// Not a resolvable function: it may still be a call through a func-typed
		// struct field the call site bound for us.
		codes.union(f.fieldCallCodes(call))
		return codes
	}

	// A callee with no error result returns no error, whatever it calls. Walking
	// it anyway is not only wasted: the http.ResponseWriter wrappers each call
	// the next one's WriteHeader, so dispatch over every wrapper recurses
	// through all of them, and as a cycle none of it is cached.
	if !returnsError(fn) {
		return codes
	}

	if code, ok := f.a.errorConstructor(fn); ok {
		codes.add(code)
		return codes
	}

	// A wrapped error still reaches the client with its own code: the API
	// boundary uses errors.As, which unwraps. So fmt.Errorf("%w: ...", ErrX())
	// returns ErrX as far as the spec is concerned.
	if wrapped, ok := f.wrappedErrors(call, fn); ok {
		for _, arg := range wrapped {
			codes.union(f.evalErr(arg))
		}
		return codes
	}

	// domain.ErrX(...).WithMessage(...) — the code comes from the receiver.
	if f.a.isErrorBuilder(fn) && recv != nil {
		codes.union(f.evalErr(recv))
		return codes
	}

	sig, _ := fn.Type().(*types.Signature)

	// Interface dispatch: resolve to the concrete types the receiver may hold.
	if sig != nil && sig.Recv() != nil && isInterface(sig.Recv().Type()) {
		for _, impl := range f.receiverTypes(recv, sig.Recv().Type()) {
			target := lookupMethod(impl, fn)
			if target == nil {
				continue
			}
			codes.union(f.a.funcErrors(target, f.calleeBindings(target, call), f.depth+1))
		}
		return codes
	}

	b := f.calleeBindings(fn, call)
	// Method calls like res.miss(op) put the struct in the receiver, not in
	// call.Args — bind its func-typed fields the same way as struct parameters
	// so the callee can resolve res.readMiss() / res.writeMiss().
	if sig != nil && sig.Recv() != nil && recv != nil {
		if _, isStruct := deref(sig.Recv().Type()).Underlying().(*types.Struct); isStruct {
			if fields := f.funcFieldCodes(recv); len(fields) > 0 {
				if b == nil {
					b = bindings{}
				}
				b.get(sig.Recv()).fields = fields
			}
		}
	}
	codes.union(f.a.funcErrors(fn, b, f.depth+1))
	return codes
}

// callee resolves the function a call targets, plus the receiver expression for
// method calls.
func (f *frame) callee(call *ast.CallExpr) (*types.Func, ast.Expr) {
	fun := unparen(call.Fun)
	// Strip explicit generic instantiation: f[T](...).
	for {
		switch e := fun.(type) {
		case *ast.IndexExpr:
			fun = unparen(e.X)
			continue
		case *ast.IndexListExpr:
			fun = unparen(e.X)
			continue
		}
		break
	}

	switch e := fun.(type) {
	case *ast.Ident:
		fn, _ := f.info_().Uses[e].(*types.Func)
		return fn, nil
	case *ast.SelectorExpr:
		if sel := f.info_().Selections[e]; sel != nil {
			fn, _ := sel.Obj().(*types.Func)
			return fn, e.X
		}
		// Package-qualified call: domain.ErrX(...).
		fn, _ := f.info_().Uses[e.Sel].(*types.Func)
		return fn, nil
	}
	return nil, nil
}

// receiverTypes narrows an interface receiver to the concrete types it may
// hold: the call-site binding when there is one, otherwise every module-local
// implementation.
func (f *frame) receiverTypes(recv ast.Expr, ifaceType types.Type) []types.Type {
	if recv != nil {
		if concrete := f.concreteTypesOf(recv); len(concrete) > 0 {
			return concrete
		}
	}
	iface, _ := ifaceType.Underlying().(*types.Interface)
	return f.a.implementations(iface)
}

// concreteTypesOf reports the non-interface types an expression may hold,
// either from its static type or from a call-site binding.
func (f *frame) concreteTypesOf(expr ast.Expr) []types.Type {
	if v := f.object(expr); v != nil && len(f.env[v]) > 0 {
		return f.env[v]
	}
	t := f.info_().TypeOf(expr)
	if t == nil || isInterface(t) {
		return nil
	}
	if _, ok := deref(t).(*types.Named); !ok {
		return nil
	}
	return []types.Type{t}
}

// calleeBindings tells the callee what this call site knows about its
// interface-typed and error-typed parameters.
func (f *frame) calleeBindings(fn *types.Func, call *ast.CallExpr) bindings {
	sig, _ := fn.Origin().Type().(*types.Signature)
	if sig == nil || sig.Params().Len() == 0 {
		return nil
	}

	// A method call's AST args exclude the receiver.
	args := call.Args
	out := bindings{}

	for i := range sig.Params().Len() {
		param := sig.Params().At(i)

		var group []ast.Expr
		if sig.Variadic() && i == sig.Params().Len()-1 {
			if call.Ellipsis.IsValid() {
				continue // f(xs...) — element types unknown without more work.
			}
			if i < len(args) {
				group = args[i:]
			}
		} else if i < len(args) {
			group = args[i : i+1]
		}

		elem := param.Type()
		if sig.Variadic() && i == sig.Params().Len()-1 {
			if slice, ok := elem.Underlying().(*types.Slice); ok {
				elem = slice.Elem()
			}
		}

		for _, arg := range group {
			if isInterface(elem) {
				for _, t := range f.concreteTypesOf(arg) {
					bd := out.get(param)
					if !containsType(bd.types, t) {
						bd.types = append(bd.types, t)
					}
				}
			}
			if implementsError(elem) {
				if codes := f.evalErr(arg); len(codes) > 0 {
					bd := out.get(param)
					if bd.codes == nil {
						bd.codes = codeSet{}
					}
					bd.codes.union(codes)
				}
			}
			if _, isStruct := deref(elem).Underlying().(*types.Struct); isStruct {
				if fields := f.funcFieldCodes(arg); len(fields) > 0 {
					out.get(param).fields = fields
				}
			}
			if konst, ok := f.constValue(arg); ok && len(group) == 1 {
				out.get(param).konst = konst
			}
		}
	}

	for v, bd := range out {
		if len(bd.types) == 0 && len(bd.codes) == 0 && len(bd.fields) == 0 && bd.konst == nil {
			delete(out, v)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (f *frame) funcLitErrors(lit *ast.FuncLit) codeSet {
	sig, _ := f.info_().TypeOf(lit).(*types.Signature)
	if sig == nil || f.depth > maxDepth {
		return nil
	}
	sub := f.nested()
	for range maxIterations {
		if !sub.walkStmts(lit.Body.List, sig, sub.out) {
			break
		}
	}
	return sub.out
}

// condResult is how much a condition could be decided before walking it.
type condResult int

const (
	condUnknown condResult = iota
	condTrue
	condFalse
)

// condValue decides an == or != comparison when one side is a parameter the
// call site bound to a constant and the other is a constant expression.
// Anything else stays unknown, and both branches are walked as before.
func (f *frame) condValue(cond ast.Expr) condResult {
	bin, ok := unparen(cond).(*ast.BinaryExpr)
	if !ok || (bin.Op != token.EQL && bin.Op != token.NEQ) {
		return condUnknown
	}

	left, okL := f.constValue(bin.X)
	right, okR := f.constValue(bin.Y)
	if !okL || !okR {
		return condUnknown
	}

	equal := constant.Compare(left, token.EQL, right)
	if bin.Op == token.NEQ {
		equal = !equal
	}
	if equal {
		return condTrue
	}
	return condFalse
}

// constValue reads an expression's constant value: either the literal constant
// the type checker folded, or the one bound to a parameter at the call site.
func (f *frame) constValue(e ast.Expr) (constant.Value, bool) {
	if v := f.object(e); v != nil {
		if bound, ok := f.constEnv[v]; ok && bound != nil {
			return bound, true
		}
	}
	if tv, ok := f.info_().Types[unparen(e)]; ok && tv.Value != nil {
		return tv.Value, true
	}
	return nil, false
}

// fieldCallCodes resolves a call made through a func-typed struct field
// (res.readMiss()) using the binding its call site supplied. Without a binding
// there is nothing to resolve: the field's value is chosen by whoever built the
// struct, not by the function being analyzed.
func (f *frame) fieldCallCodes(call *ast.CallExpr) codeSet {
	sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	v := f.object(sel.X)
	if v == nil {
		return nil
	}
	return f.fieldEnv[v][sel.Sel.Name]
}

// funcFieldCodes resolves arg to a struct composite literal and returns, per
// func-typed field, the codes calling that field can raise. Both forms the
// access rows use are handled: a bare constructor reference
// (readMiss: domain.ErrUserNotFound) and a literal that decorates one
// (writeMiss: func() domain.Error { return domain.ErrUserInvalid()... }).
//
// When arg is a parameter/local already bound with field codes (for example
// Handler.requireProjectAccess forwarding its `res` into the package-level
// helper), pass that binding through — compositeLit only resolves package-level
// vars and inline literals.
func (f *frame) funcFieldCodes(arg ast.Expr) map[string]codeSet {
	if id, ok := unparen(arg).(*ast.Ident); ok {
		if v := f.object(id); v != nil {
			if fields := f.fieldEnv[v]; len(fields) > 0 {
				return fields
			}
		}
	}

	pkg, lit := f.compositeLit(arg)
	if lit == nil {
		return nil
	}

	out := map[string]codeSet{}
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		if codes := f.a.funcValueCodes(pkg, kv.Value, f.depth+1); len(codes) > 0 {
			out[key.Name] = codes
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// compositeLit resolves an expression to the struct literal behind it, either
// written inline or held by a package-level variable, along with the package
// whose type info types it.
func (f *frame) compositeLit(arg ast.Expr) (*packages.Package, *ast.CompositeLit) {
	switch e := unparen(arg).(type) {
	case *ast.CompositeLit:
		return f.info.pkg, e
	case *ast.Ident:
		v, _ := f.info_().Uses[e].(*types.Var)
		if v == nil {
			return nil, nil
		}
		init, ok := f.a.vars[v]
		if !ok {
			return nil, nil
		}
		lit, _ := unparen(init.expr).(*ast.CompositeLit)
		return init.pkg, lit
	}
	return nil, nil
}

// funcValueCodes evaluates a func-valued expression — a reference to a function
// or a literal — to the error codes calling it can raise.
func (a *analyzer) funcValueCodes(pkg *packages.Package, expr ast.Expr, depth int) codeSet {
	if pkg == nil || depth > maxDepth {
		return nil
	}

	if lit, ok := unparen(expr).(*ast.FuncLit); ok {
		f := &frame{
			a:        a,
			info:     &funcInfo{pkg: pkg},
			depth:    depth,
			env:      map[*types.Var][]types.Type{},
			vars:     map[*types.Var]codeSet{},
			fieldEnv: map[*types.Var]map[string]codeSet{},
			constEnv: map[*types.Var]constant.Value{},
			out:      codeSet{},
		}
		return f.funcLitErrors(lit)
	}

	var fn *types.Func
	switch e := unparen(expr).(type) {
	case *ast.Ident:
		fn, _ = pkg.TypesInfo.Uses[e].(*types.Func)
	case *ast.SelectorExpr:
		fn, _ = pkg.TypesInfo.Uses[e.Sel].(*types.Func)
	}
	if fn == nil {
		return nil
	}
	return a.funcErrors(fn, nil, depth)
}

// wrappedErrors recognizes the wrapping constructors and returns the arguments
// whose error chains survive into the result.
//
// fmt.Errorf only wraps when its format has a %w verb; without one the cause is
// flattened to text and its code is gone. A non-literal format is treated as
// wrapping, since guessing the other way would silently drop a real code.
func (f *frame) wrappedErrors(call *ast.CallExpr, fn *types.Func) ([]ast.Expr, bool) {
	if fn.Pkg() == nil {
		return nil, false
	}

	switch {
	case fn.Pkg().Path() == "fmt" && fn.Name() == "Errorf":
		if len(call.Args) < 2 {
			return nil, false
		}
		if format, ok := stringLiteral(call.Args[0]); ok && !strings.Contains(format, "%w") {
			return nil, false
		}
		return call.Args[1:], true

	case fn.Pkg().Path() == "errors" && fn.Name() == "Join":
		return call.Args, true
	}
	return nil, false
}

func stringLiteral(e ast.Expr) (string, bool) {
	lit, ok := unparen(e).(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(lit.Value)
	if err != nil {
		return "", false
	}
	return value, true
}

// errorUnwrapSource recognizes the unwrap helpers whose target is the call's
// first result — errors.AsType[T](err) and errors.Unwrap(err) — and returns the
// error expression being unwrapped. errors.As is deliberately absent: its first
// result is a bool and its target is the second argument, so it is handled by
// [frame.bindAsTarget] instead.
func (f *frame) errorUnwrapSource(call *ast.CallExpr) (ast.Expr, bool) {
	fn, _ := f.callee(call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "errors" {
		return nil, false
	}
	switch fn.Name() {
	case "AsType", "Unwrap":
		if len(call.Args) > 0 {
			return call.Args[0], true
		}
	}
	return nil, false
}

// bindAsTarget propagates the inspected error's codes into the pointer target
// of errors.As(err, &target), and reports whether that changed anything.
//
// The codebase idiom is errors.AsType, whose target is the call's first result,
// but errors.As writes through its second argument instead — so neither the
// assignment's LHS (a bool) nor the call's result carries the error, and the
// call can appear where no assignment does at all:
//
//	if errors.As(err, &de) { return de }
//
// Missing that would silently drop de's codes from the operation's spec, which
// is exactly the client decode failure this analysis exists to prevent.
func (f *frame) bindAsTarget(call *ast.CallExpr) bool {
	fn, _ := f.callee(call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "errors" || fn.Name() != "As" {
		return false
	}
	if len(call.Args) < 2 {
		return false
	}
	unary, ok := unparen(call.Args[1]).(*ast.UnaryExpr)
	if !ok || unary.Op != token.AND {
		return false
	}
	v := f.object(unary.X)
	if v == nil {
		return false
	}
	return f.varSet(v).union(f.evalErr(call.Args[0]))
}

// bindAsTargets binds every errors.As target inside expr. Expressions that are
// not assignment right-hand sides — an if condition, a switch tag — are not
// otherwise walked for calls, and errors.As binds through an argument rather
// than through a result, so it has to be looked for explicitly.
func (f *frame) bindAsTargets(expr ast.Expr) bool {
	if expr == nil {
		return false
	}
	changed := false
	ast.Inspect(expr, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && f.bindAsTarget(call) {
			changed = true
		}
		return true
	})
	return changed
}

// resultImplementsError reports whether the i-th result of a call is an error.
func (f *frame) resultImplementsError(call *ast.CallExpr, i int) bool {
	t := f.info_().TypeOf(call)
	if tuple, ok := t.(*types.Tuple); ok {
		if i >= tuple.Len() {
			return false
		}
		return implementsError(tuple.At(i).Type())
	}
	return i == 0 && implementsError(t)
}

// ---- Type helpers -----------------------------------------------------------

var errorType = types.Universe.Lookup("error").Type().Underlying().(*types.Interface)

func implementsError(t types.Type) bool {
	if t == nil {
		return false
	}
	if _, ok := t.(*types.Tuple); ok {
		return false
	}
	return types.Implements(t, errorType) || types.Implements(types.NewPointer(t), errorType)
}

func isInterface(t types.Type) bool {
	if t == nil {
		return false
	}
	_, ok := t.Underlying().(*types.Interface)
	return ok
}

func deref(t types.Type) types.Type {
	if ptr, ok := t.(*types.Pointer); ok {
		return ptr.Elem()
	}
	return t
}

func unparen(e ast.Expr) ast.Expr {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			return e
		}
		e = p.X
	}
}

func containsType(list []types.Type, t types.Type) bool {
	for _, existing := range list {
		if types.Identical(existing, t) {
			return true
		}
	}
	return false
}

// returnsError reports whether one of fn's results can carry an error, the
// only place an error reaches a caller.
func returnsError(fn *types.Func) bool {
	sig, _ := fn.Type().(*types.Signature)
	if sig == nil {
		return true
	}
	results := sig.Results()
	for v := range results.Variables() {
		if implementsError(v.Type()) {
			return true
		}
	}
	return false
}

// keepsConstant reports whether the parameter v still holds value throughout
// the function: nothing writes to it, except a strings.TrimSpace of itself that
// leaves the value as it was. A write through a pointer cannot be followed, so
// taking the address counts as one, as does calling a pointer-receiver method.
func keepsConstant(info *funcInfo, v *types.Var, value constant.Value) bool {
	typeInfo := info.pkg.TypesInfo
	isParam := func(e ast.Expr) bool {
		ident, ok := ast.Unparen(e).(*ast.Ident)
		return ok && typeInfo.Uses[ident] == v
	}
	trimsItself := func(e ast.Expr) bool {
		call, ok := ast.Unparen(e).(*ast.CallExpr)
		if !ok || len(call.Args) != 1 || !isParam(call.Args[0]) || value.Kind() != constant.String {
			return false
		}
		fun, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
		if !ok {
			return false
		}
		callee, ok := typeInfo.Uses[fun.Sel].(*types.Func)
		text := constant.StringVal(value)
		return ok && callee.FullName() == "strings.TrimSpace" && strings.TrimSpace(text) == text
	}
	kept := true
	ast.Inspect(info.decl.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for i, lhs := range n.Lhs {
				if isParam(lhs) && (n.Tok != token.ASSIGN || len(n.Lhs) != len(n.Rhs) || !trimsItself(n.Rhs[i])) {
					kept = false
				}
			}
		case *ast.IncDecStmt:
			if isParam(n.X) {
				kept = false
			}
		case *ast.RangeStmt:
			if (n.Key != nil && isParam(n.Key)) || (n.Value != nil && isParam(n.Value)) {
				kept = false
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND && isParam(n.X) {
				kept = false
			}
		case *ast.SelectorExpr:
			selection := typeInfo.Selections[n]
			if selection == nil || selection.Kind() != types.MethodVal || !isParam(n.X) {
				break
			}
			if sig, ok := selection.Obj().Type().(*types.Signature); ok {
				if _, pointer := sig.Recv().Type().(*types.Pointer); pointer {
					kept = false
				}
			}
		}
		return kept
	})
	return kept
}
