// gen_openapi_errors generates each operation's OpenAPI error responses, one per
// HTTP status code the server answers its errors with, and the responses every
// operation shares. The status of each error code is read from the error
// mappings in internal/api ([errorstatus]).
//
// The error set of a service method is inferred from the implementation by
// [erroranalysis], which follows the error value through the call graph. The
// "errors:" doc comments on the service interfaces are no longer the source of
// truth; where one disagrees with the code, the generator reports the drift and
// the code wins.
//
// # Bootstrapping a pruned tree
//
// That inference type-loads the module, and the module does not type-check
// until ogen has written internal/api/generated — which ogen produces from a spec whose
// endpoints $ref the very files written here. On a tree that still holds its
// generated output the cycle is invisible; on a pruned one no directive order
// resolves it, because it closes through this generator's own chain.
//
// So the generator breaks it itself, rather than leaving it to whoever invokes
// it. When the ogen output is absent it runs two prerequisites before analyzing:
//
//   - the enumer directives, because the analysis also needs their output and
//     `go generate ./...` reaches internal/ only after api/;
//   - the ogen directives, over a placeholder spec written here that gives every
//     operation every known error code. That spec is wrong but complete, which
//     is all ogen needs, and it is deliberately a superset: whatever types the
//     honest pass makes ogen generate, the placeholder made it generate too.
//
// The analysis then runs against a module that compiles, the real sets
// overwrite the placeholders, and the ogen directives that follow this one in
// api/generate.go regenerate the server stubs and the public client from them. Both prerequisites shell
// out to `go generate -run`, so their commands stay declared in one place
// instead of being copied here.
//
// This is why bare `go generate ./...` and
// `turbo run generate --filter=@zitadel/server` both work from a pruned tree:
// neither of them knows about the cycle.
//
// Paths are calculated relative to this generator's location:
//   - Domain: ../../../internal/domain
//   - Service: ../../../internal/service
//   - OpenAPI: ../../openapi
package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"text/template"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/zitadel/nextgen/api/internal/erroranalysis"
	"github.com/zitadel/nextgen/api/internal/errorstatus"
	"github.com/zitadel/nextgen/internal/httputil"
)

// Regexps for `go generate -run`, matched against a directive's full source
// text. Keep them in step with the ogen directive in api/generate.go and the
// enumer ones next to the enum type declarations.
const (
	enumerDirective = "go tool enumer"
	ogenDirective   = "go tool ogen"
)

// bootstrapGuardEnv marks a `go generate` this generator spawned. The
// directives it selects cannot reach this generator, so recursion should be
// impossible; the guard turns a mis-typed filter into one clear failure rather
// than an unbounded fork bomb.
const bootstrapGuardEnv = "NEXTGEN_GENERATE_BOOTSTRAPPING"

type ErrorCode struct {
	Code     string
	Filename string
	Message  string
}

type EndpointData struct {
	// Description is the HTTP reason phrase of the status the file answers.
	Description string
	ErrorCodes  []ErrorCode
	RefPrefix   string
	// ExamplePrefix leads to components/examples/errors/, where each error
	// code's example is written once and every response that raises it
	// $refs it, instead of repeating it in up to every operation.
	ExamplePrefix string
}

type endpointOperation struct {
	operationID  string
	yamlPath     string
	requiresAuth bool
	// csrfChecked: the session cookie may authenticate the operation and it
	// changes state, so the CSRF checks can refuse it (ADR 053 §5).
	csrfChecked bool
	// personToken: the operation takes a bearer and is neither a runtime
	// (`x-zitadel-plane: app`) nor a secret-only (`x-zitadel-secret-only`)
	// operation, so it takes a token issued for a person, which the security
	// handler refuses when it lacks a scope the operation names (ADR 094 §5).
	personToken bool
	// projectOnPath: the operation names its project in the path and takes
	// a bearer, or a session cookie and is no person's own (x-zitadel-self),
	// so the security handler refuses a credential sealed by another project
	// before dispatch (auth.project_mismatch, ADR 103 §5). A person's own
	// operation reads a cookie of another project and answers
	// sess.project_mismatch itself.
	projectOnPath bool
	// hasBody: the operation reads a body, which can be longer than the server
	// takes (req.too_large).
	hasBody bool
}

// sharedResponsesDir is where the shared error responses are written, relative
// to the OpenAPI root.
const sharedResponsesDir = "components/responses"

// errorsDir is the directory, beside an operation's methods.yaml, that holds the
// error responses this generator writes for the operations in it.
const errorsDir = "errors"

// sharedResponses are the errors any operation can answer with, the same way
// everywhere: a request the schema rejects, a missing credential, a body that is
// too long, and the server's own faults. An operation whose errors at one of
// these statuses are exactly these references the shared response instead of a
// copy of its own.
var sharedResponses = map[int][]string{
	http.StatusBadRequest:            {"req.invalid"},
	http.StatusUnauthorized:          {"auth.unauthorized"},
	http.StatusRequestEntityTooLarge: {"req.too_large"},
	http.StatusInternalServerError:   {"internal"},
	http.StatusNotImplemented:        {"not_implemented"},
	http.StatusServiceUnavailable:    {"platform.unavailable", "unavailable"},
	http.StatusMisdirectedRequest:    {"cell.misdirected"},
}

// serverFaultStatuses carry only the server's own faults. An operation that
// answers one of them with a domain error gets a warning: that error has no
// status of its own and falls through to the server's default.
var serverFaultStatuses = map[int]bool{
	http.StatusInternalServerError: true,
	http.StatusNotImplemented:      true,
	http.StatusServiceUnavailable:  true,
}

// generatedHeader opens every file this generator writes, so it can tell its
// own output from a hand-written file of the same name.
const generatedHeader = "# generated by gen_openapi_errors; DO NOT EDIT"

const defaultResponseTemplate = `# generated by gen_openapi_errors; DO NOT EDIT
description: {{ .Description }}
content:
  application/json:
    schema:
      oneOf:
{{- range .ErrorCodes }}
        - $ref: '{{ $.RefPrefix }}{{ .Filename }}.yaml'
{{- end }}
      discriminator:
        propertyName: code
        mapping:
{{- range .ErrorCodes }}
          {{ .Code }}: '{{ $.RefPrefix }}{{ .Filename }}.yaml'
{{- end }}
    examples:
{{- range .ErrorCodes }}
      {{ .Code }}:
        $ref: '{{ $.ExamplePrefix }}{{ .Filename }}.yaml'
{{- end }}
`

const errorExampleTemplate = `# generated by gen_openapi_errors; DO NOT EDIT
summary: {{ .Code }}
value:
  code: {{ .Code }}
  message: {{ yamlScalar .Message }}
`

// yamlScalar renders s as a single-quoted YAML scalar. Error messages are free
// text and several contain ": " ("flow definition: not found"), which YAML
// parses as a nested mapping when left bare.
func yamlScalar(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func main() {
	// Get the directory where this generator is located
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		_, _ = fmt.Fprintln(os.Stderr, "Failed to get current file path")
		os.Exit(1)
	}
	generatorDir := filepath.Dir(filename)

	// Calculate paths relative to generator location
	// Generator is at: api/cmd/gen_openapi_errors/main.go
	moduleRoot := filepath.Join(generatorDir, "../../..")
	// Where api/generate.go lives, and so where its ogen directive runs.
	apiDir := filepath.Join(generatorDir, "../..")
	domainPath := filepath.Join(generatorDir, "../../../internal/domain")
	servicePath := filepath.Join(generatorDir, "../../../internal/service")
	internalAPIPath := filepath.Join(generatorDir, "../../../internal/api")
	openapiBasePath := filepath.Join(generatorDir, "../../openapi")

	// Step 1: Parse domain package to build error function -> error info mapping
	errorMapping := buildErrorMapping(domainPath)
	fmt.Printf("📋 Discovered %d error codes from domain package\n", len(errorMapping))

	codeOf := make(map[string]string, len(errorMapping))
	for errFunc, info := range errorMapping {
		codeOf[errFunc] = info.code
	}
	statuses, err := errorstatus.Read(internalAPIPath, codeOf)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "❌ Error reading error statuses: %v\n", err)
		os.Exit(1)
	}

	// Step 2: Define endpoint mappings
	endpoints, err := discoverEndpointsWithDefaultErrorResponse(openapiBasePath)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "❌ Error discovering endpoint operations: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("📋 Discovered %d endpoint operations with default error responses\n", len(endpoints))

	tmpl := template.Must(template.New("default").
		Funcs(template.FuncMap{"yamlScalar": yamlScalar}).
		Parse(defaultResponseTemplate))

	if err := writeErrorExamples(errorMapping, openapiBasePath); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "❌ Error writing error examples: %v\n", err)
		os.Exit(1)
	}

	// Step 3: On a pruned tree the analysis below has nothing to analyze — the
	// module does not type-check until ogen has run, and ogen cannot run until
	// this generator has written a spec. Break the cycle with a placeholder
	// pass; see the package comment.
	if !ogenOutputExists(moduleRoot) {
		// The placeholder pass rewrites methods.yaml to type-check, and would
		// leave the real pass a different starting point than a populated
		// tree gives it: put every file back once the stubs exist.
		originals := snapshotMethodsFiles(endpoints)
		beforeExit = func() { restoreMethodsFiles(originals) }
		bootstrapOgenOutput(moduleRoot, apiDir, func() {
			allErrorFuncs := slices.Sorted(maps.Keys(errorMapping))
			writeErrorResponses(endpoints, tmpl, errorMapping, statuses, openapiBasePath, true,
				func(endpointOperation) []string { return allErrorFuncs })
		})
		restoreMethodsFiles(originals)
		beforeExit = nil
	}

	// Step 4: Infer each service method's error set from its implementation,
	// then hold the hand-written "errors:" comments up against it.
	analyzed, err := erroranalysis.Analyze(erroranalysis.Config{Dir: moduleRoot})
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "❌ Error analyzing service error paths: %v\n", err)
		if !ogenOutputExists(moduleRoot) {
			_, _ = fmt.Fprintf(os.Stderr,
				"\ninternal/api/generated is still missing, so the module cannot type-check and\n"+
					"this analysis cannot run. The bootstrap pass should have written it — check that\n"+
					"the ogen directives in api/generate.go still match the %q filter.\n", ogenDirective)
		}
		os.Exit(1)
	}
	allMethods := methodErrorsFromAnalysis(analyzed)
	fmt.Printf("📋 Inferred error sets for %d service methods\n", len(allMethods))

	reportCommentDrift(parseAllServiceFiles(servicePath), allMethods)

	serviceMethodByOperation, err := discoverServiceMethodByOperation(internalAPIPath, endpoints)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "❌ Error reflecting API handler service calls: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("📋 Reflected %d operation-to-service mappings from API handlers\n", len(serviceMethodByOperation))

	// Step 5: Generate error response files for each endpoint
	writeErrorResponses(endpoints, tmpl, errorMapping, statuses, openapiBasePath, false, func(endpoint endpointOperation) []string {
		// The handler method is the real entry point: it raises errors of its
		// own — the authorization guard answers a foreign project with the
		// resource's not-found before any service is reached — and the walk
		// follows it into whatever services it calls.
		//
		// The reflected service union below is kept as a floor rather than
		// replaced. It only sees interface-typed handler fields, so it is the
		// narrower of the two, but unioning guarantees no operation advertises
		// less than it did before the handler walk existed: a spec that lists
		// an error the server never sends is harmless, while one that omits an
		// error it does send makes the generated client fail to decode it.
		handlerKey := "Handler." + operationIDToHandlerMethod(endpoint.operationID)
		handlerMethod, hasHandler := allMethods[handlerKey]

		// Operations whose handler could not be analyzed still fall back to the
		// union of the services it was reflected as calling.
		serviceMethods, hasServices := serviceMethodByOperation[endpoint.operationID]

		var errFuncs []string
		if hasHandler {
			errFuncs = append(errFuncs, handlerMethod.errorFuncs...)
		}
		for _, serviceMethod := range serviceMethods {
			method, ok := allMethods[serviceMethod]
			if !ok {
				fmt.Printf("⚠️  Service method %s not found, skipping it for %s\n", serviceMethod, endpoint.operationID)
				continue
			}
			errFuncs = append(errFuncs, method.errorFuncs...)
		}

		// Nothing to walk — an operation specced before its handler exists, or
		// one whose handler is not named after it. It still gets a file, holding
		// what the boundary raises with no handler behind it.
		//
		// Writing nothing here would make the output depend on the starting
		// state: on a pruned tree the operation would keep the bootstrap
		// placeholder's every-code superset, on a populated one whatever was
		// committed last. Deleting the file instead is not available either —
		// most operations $ref it by name from methods.yaml, so a missing file
		// is an unresolvable spec rather than a smaller one.
		if !hasHandler && !hasServices {
			fmt.Printf("⚠️  No handler or reflected service mapping for %s (%s); writing boundary errors only\n",
				endpoint.operationID, endpoint.yamlPath)
			errFuncs = append(errFuncs, boundaryErrors...)
		}

		return errFuncs
	})

	fmt.Println("\n💡 Generated operation-specific error response files")
}

// placeholder marks the bootstrap pass, which reports nothing: it gives every
// operation every code, so its warnings would be noise.
//
// writeErrorResponses renders, for every operation — never a subset — one
// errors/<operationID>-<status>.yaml per HTTP status code its errors are
// answered with, or a reference to the shared response for that status, and
// points the operation's methods.yaml entries at them. A pass that wrote files for
// some operations and left others as it found them would produce output that
// depends on what was already on disk, which is exactly the property
// @zitadel/server#check-generate exists to deny.
//
// errorFuncsFor supplies the operation's error constructors; the transport and
// security codes every operation can raise are added here rather than by each
// caller.
func writeErrorResponses(
	endpoints []endpointOperation,
	tmpl *template.Template,
	errorMapping map[string]errorInfo,
	statuses map[string]int,
	openapiBasePath string,
	placeholder bool,
	errorFuncsFor func(endpointOperation) []string,
) {
	writeSharedResponses(tmpl, errorMapping, openapiBasePath)
	faults := map[string][]string{}
	unlisted := map[string][]string{}
	overridden := map[string]bool{}

	for _, endpoint := range endpoints {
		operationErrFuncs := errorFuncsFor(endpoint)

		// Cloned: the bootstrap pass hands the same slice to every operation.
		errFuncs := slices.Clone(operationErrFuncs)
		errFuncs = append(errFuncs, transportErrors...)
		if endpoint.requiresAuth {
			errFuncs = append(errFuncs, securityErrors...)
		}
		if endpoint.csrfChecked {
			errFuncs = append(errFuncs, csrfErrors...)
		}
		if endpoint.personToken {
			errFuncs = append(errFuncs, personTokenErrors...)
		}
		if endpoint.projectOnPath {
			errFuncs = append(errFuncs, projectOnPathErrors...)
		}
		if !servedEverywhere[endpoint.operationID] {
			errFuncs = append(errFuncs, routingErrors...)
		}
		if endpoint.hasBody {
			errFuncs = append(errFuncs, bodyErrors...)
		}
		errFuncs = slices.DeleteFunc(errFuncs, func(errFunc string) bool {
			return slices.Contains(remappedErrors, errFunc)
		})
		if excluded := operationExcludedErrors[endpoint.operationID]; len(excluded) > 0 {
			errFuncs = slices.DeleteFunc(errFuncs, func(errFunc string) bool {
				return slices.Contains(excluded, errFunc)
			})
		}
		sort.Strings(errFuncs)
		errFuncs = slices.Compact(errFuncs)

		// Convert error functions to error codes using the auto-discovered mapping
		var errorCodes []ErrorCode
		for _, errFunc := range errFuncs {
			if errInfo, ok := errorMapping[errFunc]; ok {
				errorCodes = append(errorCodes, ErrorCode{
					Code:     errInfo.code,
					Filename: strings.ReplaceAll(errInfo.code, ".", "-"),
					Message:  errInfo.message,
				})
			} else {
				fmt.Printf("⚠️  Unknown error function %s in %s\n", errFunc, endpoint.operationID)
			}
		}

		// Unreachable while transportErrors maps: every operation gets at least
		// that. If it ever does not, the mapping is broken, and skipping the
		// write would leave a stale file behind — the same starting-state
		// dependence the loop is built to avoid. Fail instead.
		if len(errorCodes) == 0 {
			_, _ = fmt.Fprintf(os.Stderr,
				"❌ No known error codes for %s (%s): none of %v resolve against the domain package.\n",
				endpoint.operationID, endpoint.yamlPath, errFuncs)
			fail()
		}

		// Calculate relative path from endpoint directory to components/schemas/errors/
		endpointDir := filepath.Dir(endpoint.yamlPath)
		relPath := strings.TrimPrefix(endpointDir, openapiBasePath+string(os.PathSeparator))
		depth := strings.Count(relPath, string(os.PathSeparator)) + 1
		// The operation's own responses sit one level down, in errorsDir.
		refPrefix := strings.Repeat("../", depth+1) + "components/schemas/errors/"
		examplePrefix := strings.Repeat("../", depth+1) + "components/examples/errors/"

		// One response file per status, holding the errors the server answers
		// that operation with that status.
		customized, err := customizedStatuses(endpoint.yamlPath, endpoint.operationID)
		if err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "❌ Error reading %s: %v\n", endpoint.yamlPath, err)
			fail()
		}
		byStatus := map[int][]ErrorCode{}
		handWrittenCodes := map[int][]string{}
		for _, errorCode := range errorCodes {
			status := responseStatus(statuses, endpoint.operationID, errorCode.Code)
			if _, ok := operationStatuses[endpoint.operationID][errorCode.Code]; ok {
				overridden[endpoint.operationID+" "+errorCode.Code] = true
			}
			if handWritten, ok := customized[status]; ok {
				if !handWritten.admits(errorCode.Code) {
					unlisted[fmt.Sprintf("%s %d", endpoint.operationID, status)] = append(
						unlisted[fmt.Sprintf("%s %d", endpoint.operationID, status)], errorCode.Code)
				}
				if !handWritten.codes[errorCode.Code] {
					handWrittenCodes[status] = append(handWrittenCodes[status], errorCode.Code)
				}
				continue
			}
			byStatus[status] = append(byStatus[status], errorCode)
		}

		written := map[int]string{}
		for status, codes := range byStatus {
			// The placeholder pass writes every operation its own files: a
			// /platform twin (gen_platform_paths) may already reference the one
			// the honest pass gives its project operation, and a shared
			// reference here would leave that file missing for ogen. The
			// honest pass removes the ones it does not write.
			if !placeholder && sameCodes(codes, sharedResponses[status]) {
				written[status] = strings.Repeat("../", depth) + sharedResponsesDir + "/" + sharedResponseName(status)
				continue
			}
			if serverFaultStatuses[status] {
				for _, code := range codes {
					if !slices.Contains(sharedResponses[status], code.Code) {
						faults[code.Code] = append(faults[code.Code], endpoint.operationID)
					}
				}
			}

			var buf strings.Builder
			if err := tmpl.Execute(&buf, EndpointData{
				Description:   http.StatusText(status),
				ErrorCodes:    codes,
				RefPrefix:     refPrefix,
				ExamplePrefix: examplePrefix,
			}); err != nil {
				_, _ = fmt.Fprintf(os.Stderr, "❌ Error generating %s: %v\n", endpoint.operationID, err)
				fail()
			}

			filename := path.Join(errorsDir, fmt.Sprintf("%s-%s.yaml", endpoint.operationID, statusSlug(status)))
			outputPath := filepath.Join(filepath.Dir(endpoint.yamlPath), filepath.FromSlash(filename))
			if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
				_, _ = fmt.Fprintf(os.Stderr, "❌ Error creating %s: %v\n", filepath.Dir(outputPath), err)
				fail()
			}
			if err := os.WriteFile(outputPath, []byte(buf.String()), 0o644); err != nil {
				_, _ = fmt.Fprintf(os.Stderr, "❌ Error writing %s: %v\n", outputPath, err)
				fail()
			}
			written[status] = filename
		}

		defaultRef := strings.Repeat("../", depth) + "components/error-details.yaml"
		if err := setErrorResponses(endpoint.yamlPath, endpoint.operationID, written, defaultRef); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "❌ Error updating %s: %v\n", endpoint.yamlPath, err)
			fail()
		}
		if err := setErrorCodeLists(endpoint.yamlPath, endpoint.operationID, handWrittenCodes); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "❌ Error updating %s: %v\n", endpoint.yamlPath, err)
			fail()
		}
		removeStaleErrorResponses(filepath.Dir(endpoint.yamlPath), endpoint.operationID, written)

		fmt.Printf("✅ Generated %d error responses for %s (%d errors)\n", len(written), endpoint.operationID, len(errorCodes))
	}

	if placeholder {
		return
	}
	reportFaults(faults)
	if err := unlistedError(unlisted); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		fail()
	}
	if err := unusedStatusError(overridden); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		fail()
	}
}

// writeSharedResponses renders components/responses/<status>-response.yaml for every
// shared error response, which operations reference instead of a copy.
func writeSharedResponses(tmpl *template.Template, errorMapping map[string]errorInfo, openapiBasePath string) {
	byCode := map[string]errorInfo{}
	for _, info := range errorMapping {
		byCode[info.code] = info
	}
	dir := filepath.Join(openapiBasePath, sharedResponsesDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "❌ Error creating %s: %v\n", dir, err)
		fail()
	}
	for status, codes := range sharedResponses {
		var errorCodes []ErrorCode
		for _, code := range codes {
			info, ok := byCode[code]
			if !ok {
				_, _ = fmt.Fprintf(os.Stderr, "❌ Shared %d response names %s, which the domain package does not define\n", status, code)
				fail()
			}
			errorCodes = append(errorCodes, ErrorCode{Code: code, Filename: strings.ReplaceAll(code, ".", "-"), Message: info.message})
		}
		var buf strings.Builder
		if err := tmpl.Execute(&buf, EndpointData{
			Description:   http.StatusText(status),
			ErrorCodes:    errorCodes,
			RefPrefix:     "../schemas/errors/",
			ExamplePrefix: "../examples/errors/",
		}); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "❌ Error generating the shared %d response: %v\n", status, err)
			fail()
		}
		path := filepath.Join(dir, sharedResponseName(status))
		if err := os.WriteFile(path, []byte(buf.String()), 0o644); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "❌ Error writing %s: %v\n", path, err)
			fail()
		}
	}
}

// reportFaults warns about each domain error the server answers with one of
// its own fault statuses: no error mapping gives it a status, so it falls
// through to the default 500, which is rarely what its author meant.
func reportFaults(faults map[string][]string) {
	if len(faults) == 0 {
		return
	}
	fmt.Printf("\n⚠️  %d domain errors have no HTTP status code of their own and are answered as a server fault:\n", len(faults))
	for _, code := range slices.Sorted(maps.Keys(faults)) {
		operations := slices.Compact(slices.Sorted(slices.Values(faults[code])))
		fmt.Printf("   %s (%d operations: %s)\n", code, len(operations), strings.Join(operations, ", "))
	}
}

// unlistedError reports each operation whose hand-written response for a
// status does not admit an error the server answers with that status, or nil
// when there is none. A client cannot decode such an error, since the
// hand-written response is the only one the status has.
func unlistedError(unlisted map[string][]string) error {
	if len(unlisted) == 0 {
		return nil
	}
	var message strings.Builder
	fmt.Fprintf(&message, "%d hand-written responses do not admit every error the server sends with their status:", len(unlisted))
	for _, key := range slices.Sorted(maps.Keys(unlisted)) {
		codes := slices.Compact(slices.Sorted(slices.Values(unlisted[key])))
		fmt.Fprintf(&message, "\n   %s: %s", key, strings.Join(codes, ", "))
	}
	return errors.New(message.String())
}

// beforeExit, when set, runs before the generator exits on a failure: the
// placeholder pass sets it to put back the methods.yaml files it rewrote, so a
// failure there never leaves them in its placeholder state.
var beforeExit func()

// fail exits the generator on a failure, after beforeExit.
func fail() {
	if beforeExit != nil {
		beforeExit()
	}
	os.Exit(1)
}

// snapshotMethodsFiles reads every methods.yaml the endpoints live in.
func snapshotMethodsFiles(endpoints []endpointOperation) map[string][]byte {
	originals := map[string][]byte{}
	for _, endpoint := range endpoints {
		if _, seen := originals[endpoint.yamlPath]; seen {
			continue
		}
		content, err := os.ReadFile(endpoint.yamlPath)
		if err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "❌ Error reading %s: %v\n", endpoint.yamlPath, err)
			os.Exit(1)
		}
		originals[endpoint.yamlPath] = content
	}
	return originals
}

// restoreMethodsFiles writes back what snapshotMethodsFiles read.
func restoreMethodsFiles(originals map[string][]byte) {
	for _, path := range slices.Sorted(maps.Keys(originals)) {
		if err := os.WriteFile(path, originals[path], 0o644); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "❌ Error restoring %s: %v\n", path, err)
			os.Exit(1)
		}
	}
}

// sharedResponseName is the file of the shared response for status. The
// "-response" suffix keeps the type the client generator names after it
// (NotImplementedResponse) apart from the error schema of the same name
// (NotImplemented).
func sharedResponseName(status int) string {
	return statusSlug(status) + "-response.yaml"
}

// sameCodes reports whether codes are exactly want, in any order.
func sameCodes(codes []ErrorCode, want []string) bool {
	if len(want) == 0 || len(codes) != len(want) {
		return false
	}
	for _, code := range codes {
		if !slices.Contains(want, code.Code) {
			return false
		}
	}
	return true
}

// writeErrorExamples renders components/examples/errors/<code>.yaml for every
// known error code — all of them, whether or not an operation raises it, so
// the output never depends on which response files this run rewrites.
func writeErrorExamples(errorMapping map[string]errorInfo, openapiBasePath string) error {
	tmpl := template.Must(template.New("example").
		Funcs(template.FuncMap{"yamlScalar": yamlScalar}).
		Parse(errorExampleTemplate))
	outDir := filepath.Join(openapiBasePath, "components/examples/errors")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}

	// Several constructors can share a code; the example is per code, so they
	// must agree on its message.
	messageByCode := map[string]string{}
	for _, errFunc := range slices.Sorted(maps.Keys(errorMapping)) {
		info := errorMapping[errFunc]
		if message, seen := messageByCode[info.code]; seen && message != info.message {
			return fmt.Errorf("%s gives code %s the message %q, another constructor %q", errFunc, info.code, info.message, message)
		}
		messageByCode[info.code] = info.message
	}

	for _, code := range slices.Sorted(maps.Keys(messageByCode)) {
		var buf strings.Builder
		if err := tmpl.Execute(&buf, ErrorCode{Code: code, Message: messageByCode[code]}); err != nil {
			return err
		}
		path := filepath.Join(outDir, strings.ReplaceAll(code, ".", "-")+".yaml")
		if err := os.WriteFile(path, []byte(buf.String()), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// bootstrapOgenOutput produces the ogen output the error analysis needs before
// that analysis is possible — the pruned-tree cycle described in the package
// comment: the server stubs (internal/api/generated), and with them the
// public client (packages/go/api), which the same directives write.
// writePlaceholderSpec fills every operation's error response with every known
// code, which is wrong but complete, and is the only spec available to
// generate from at this point.
//
// Nothing here is conditional on what is already on disk: both prerequisites
// are idempotent, and keeping the path single means
// `turbo run generate --filter=@zitadel/server` walks exactly the one
// `go generate ./...` does, so the pruned-tree generation every run starts from
// (scripts/go-generate.mjs, @zitadel/server#check-generate) covers both. The
// cost is one redundant enumer run under scripts/go-generate.mjs, which runs
// enumer before ./api.
func bootstrapOgenOutput(moduleRoot, apiDir string, writePlaceholderSpec func()) {
	if os.Getenv(bootstrapGuardEnv) != "" {
		_, _ = fmt.Fprintf(os.Stderr,
			"❌ Bootstrapping recursively: a nested `go generate` re-entered this generator.\n"+
				"   Check that the -run filters (%q, %q) still select only the directives they name.\n",
			enumerDirective, ogenDirective)
		fail()
	}

	fmt.Println("🥾 The ogen output is missing: bootstrapping it so the module type-checks.")

	// The analysis type-loads internal/domain, which does not compile without
	// its enumer output. `go generate ./...` walks api before internal, so that
	// output cannot be assumed present — pull it forward.
	runDirectives(moduleRoot, enumerDirective, "./internal/...")

	writePlaceholderSpec()

	runDirectives(apiDir, ogenDirective, ".")

	fmt.Println("🥾 Bootstrap stubs and client generated; inferring the real error sets.")
}

// runDirectives re-runs a subset of the module's own //go:generate directives.
// Selecting them by -run rather than spelling out the commands keeps each one
// declared in a single place: api/generate.go for ogen, the enum type
// declarations for enumer.
func runDirectives(dir, filter, pattern string) {
	fmt.Printf("🥾 go generate -run %q %s\n", filter, pattern)

	cmd := exec.Command("go", "generate", "-run", filter, pattern)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(), bootstrapGuardEnv+"=1")
	if err := cmd.Run(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "❌ Bootstrap step `go generate -run %q %s` failed: %v\n", filter, pattern, err)
		fail()
	}
}

// ogenOutputExists reports whether ogen has written internal/api/generated
// yet. It separates "the analysis failed" from "the analysis could not have
// run" — the second is the pruned-tree case the bootstrap pass exists for.
//
// Only the server stubs count. The public client (packages/go/api) is
// imported by the integration tests alone, whose files carry the lanes' build
// tags, so the analysis never type-loads it; the bootstrap's
// `go generate -run "go tool ogen"` still writes both.
func ogenOutputExists(moduleRoot string) bool {
	matches, err := filepath.Glob(filepath.Join(moduleRoot, "internal", "api", "generated", "*.go"))
	return err == nil && len(matches) > 0
}

func discoverServiceMethodByOperation(internalAPIPath string, endpoints []endpointOperation) (map[string][]string, error) {
	handlerMethods, err := discoverHandlerServiceMethods(internalAPIPath)
	if err != nil {
		return nil, err
	}

	serviceMethodByOperation := make(map[string][]string, len(endpoints))
	for _, endpoint := range endpoints {
		handlerMethod := operationIDToHandlerMethod(endpoint.operationID)
		if serviceMethods, ok := handlerMethods[handlerMethod]; ok {
			serviceMethodByOperation[endpoint.operationID] = serviceMethods
		}
	}

	return serviceMethodByOperation, nil
}

// discoverHandlerServiceMethods maps each Handler method to every service
// method it calls. Only interface-typed fields are matched: a service held as a
// concrete pointer has no interface for the analysis to key on.
func discoverHandlerServiceMethods(internalAPIPath string) (map[string][]string, error) {
	files, err := filepath.Glob(filepath.Join(internalAPIPath, "*.go"))
	if err != nil {
		return nil, err
	}

	fset := token.NewFileSet()
	fieldServiceInterfaces := map[string]string{}
	handlerMethods := map[string][]string{}

	for _, filePath := range files {
		file, err := parser.ParseFile(fset, filePath, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", filePath, err)
		}

		for _, decl := range file.Decls {
			genDecl, ok := decl.(*ast.GenDecl)
			if !ok || genDecl.Tok != token.TYPE {
				continue
			}

			for _, spec := range genDecl.Specs {
				typeSpec, ok := spec.(*ast.TypeSpec)
				if !ok || typeSpec.Name.Name != "Handler" {
					continue
				}

				structType, ok := typeSpec.Type.(*ast.StructType)
				if !ok {
					continue
				}

				for _, field := range structType.Fields.List {
					if len(field.Names) == 0 {
						continue
					}
					selector, ok := field.Type.(*ast.SelectorExpr)
					if !ok {
						continue
					}
					pkgIdent, ok := selector.X.(*ast.Ident)
					if !ok || pkgIdent.Name != "service" {
						continue
					}
					for _, name := range field.Names {
						fieldServiceInterfaces[name.Name] = selector.Sel.Name
					}
				}
			}
		}
	}

	for _, filePath := range files {
		file, err := parser.ParseFile(fset, filePath, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", filePath, err)
		}

		for _, decl := range file.Decls {
			funcDecl, ok := decl.(*ast.FuncDecl)
			if !ok || funcDecl.Recv == nil || funcDecl.Body == nil {
				continue
			}
			if !isHandlerReceiver(funcDecl.Recv) {
				continue
			}

			serviceCalls := make(map[string]struct{})
			ast.Inspect(funcDecl.Body, func(n ast.Node) bool {
				callExpr, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}

				outerSel, ok := callExpr.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}

				innerSel, ok := outerSel.X.(*ast.SelectorExpr)
				if !ok {
					return true
				}

				receiver, ok := innerSel.X.(*ast.Ident)
				if !ok || receiver.Name != "h" {
					return true
				}

				serviceInterface, ok := fieldServiceInterfaces[innerSel.Sel.Name]
				if !ok {
					return true
				}

				serviceCalls[serviceInterface+"."+outerSel.Sel.Name] = struct{}{}
				return true
			})

			if len(serviceCalls) == 0 {
				continue
			}
			methods := make([]string, 0, len(serviceCalls))
			for serviceMethod := range serviceCalls {
				methods = append(methods, serviceMethod)
			}
			sort.Strings(methods)
			handlerMethods[funcDecl.Name.Name] = methods
		}
	}

	return handlerMethods, nil
}

func isHandlerReceiver(recv *ast.FieldList) bool {
	if recv == nil || len(recv.List) == 0 {
		return false
	}

	typeExpr := recv.List[0].Type
	if starExpr, ok := typeExpr.(*ast.StarExpr); ok {
		typeExpr = starExpr.X
	}

	ident, ok := typeExpr.(*ast.Ident)
	return ok && ident.Name == "Handler"
}

func operationIDToHandlerMethod(operationID string) string {
	if operationID == "" {
		return ""
	}

	r, size := utf8.DecodeRuneInString(operationID)
	if r == utf8.RuneError {
		return operationID
	}
	return string(unicode.ToUpper(r)) + operationID[size:]
}

type methodsFileOperation struct {
	// Method is the HTTP method the operation is keyed under in methods.yaml.
	Method      string                         `yaml:"-"`
	OperationID string                         `yaml:"operationId"`
	Responses   map[string]methodsFileResponse `yaml:"responses"`
	// Security is a pointer so an absent key is distinguishable from
	// `security: []`: absent inherits the root spec's requirement, empty
	// overrides it to none.
	Security *[]map[string][]string `yaml:"security"`
	// Plane is `x-zitadel-plane`: "app" marks a runtime operation an
	// application calls with its project secret, never a person's token.
	Plane string `yaml:"x-zitadel-plane"`
	// SecretOnly is `x-zitadel-secret-only`: an operator's operation only a
	// project secret calls, never a person's token.
	SecretOnly bool `yaml:"x-zitadel-secret-only"`
	// PlatformOf is `x-zitadel-platform-of`: a /platform twin of a project
	// operation, whose default response is that operation's error file.
	PlatformOf string `yaml:"x-zitadel-platform-of"`
	// Self is `x-zitadel-self`: a person's own operation, which holds the
	// session it reads to its project itself.
	Self       bool `yaml:"x-zitadel-self"`
	Parameters []struct {
		Ref  string `yaml:"$ref"`
		Name string `yaml:"name"`
		In   string `yaml:"in"`
	} `yaml:"parameters"`
	RequestBody any `yaml:"requestBody"`
}

// namesProjectInPath reports whether the operation takes the project_id path
// parameter, shared or declared in place.
func namesProjectInPath(op methodsFileOperation) bool {
	for _, p := range op.Parameters {
		if strings.HasSuffix(p.Ref, "/project-id-path.yaml") || (p.Name == "project_id" && p.In == "path") {
			return true
		}
	}
	return false
}

type methodsFileResponse struct {
	Ref     string `yaml:"$ref"`
	Content map[string]struct {
		Schema struct {
			Ref string `yaml:"$ref"`
		} `yaml:"schema"`
	} `yaml:"content"`
}

// rootSecurityRequired reports whether the root spec declares a non-empty
// default security requirement, which operations inherit unless they override
// it with a `security:` key of their own.
func rootSecurityRequired(openapiBasePath string) (bool, error) {
	content, err := os.ReadFile(filepath.Join(openapiBasePath, "openapi-spec.yaml"))
	if err != nil {
		return false, err
	}

	var root struct {
		Security []map[string][]string `yaml:"security"`
	}
	if err := yaml.Unmarshal(content, &root); err != nil {
		return false, fmt.Errorf("parse openapi-spec.yaml: %w", err)
	}
	return len(root.Security) > 0, nil
}

func discoverEndpointsWithDefaultErrorResponse(openapiBasePath string) ([]endpointOperation, error) {
	endpointsRoot := filepath.Join(openapiBasePath, "endpoints")
	var endpoints []endpointOperation

	rootRequiresAuth, err := rootSecurityRequired(openapiBasePath)
	if err != nil {
		return nil, err
	}

	err = filepath.WalkDir(endpointsRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || filepath.Base(path) != "methods.yaml" {
			return nil
		}

		ops, err := parseMethodsFile(path)
		if err != nil {
			return err
		}

		for _, op := range ops {
			if op.OperationID == "" {
				continue
			}
			if !hasDefaultErrorDetailsRef(filepath.Dir(path), op) {
				continue
			}
			// A twin shares its project operation's error file; writing one of
			// its own would leave a file nothing references.
			if op.PlatformOf != "" {
				continue
			}
			requiresAuth := rootRequiresAuth
			if op.Security != nil {
				requiresAuth = len(*op.Security) > 0
			}
			endpoints = append(endpoints, endpointOperation{
				operationID:   op.OperationID,
				yamlPath:      path,
				requiresAuth:  requiresAuth,
				csrfChecked:   acceptsSessionCookie(op) && !httputil.IsSafeMethod(op.Method),
				personToken:   acceptsBearer(op) && op.Plane != "app" && !op.SecretOnly,
				projectOnPath: namesProjectInPath(op) && (acceptsBearer(op) || acceptsSessionCookie(op) && !op.Self),
				hasBody:       op.RequestBody != nil,
			})
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(endpoints, func(i, j int) bool {
		if endpoints[i].yamlPath == endpoints[j].yamlPath {
			return endpoints[i].operationID < endpoints[j].operationID
		}
		return endpoints[i].yamlPath < endpoints[j].yamlPath
	})

	return endpoints, nil
}

func parseMethodsFile(path string) ([]methodsFileOperation, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var raw map[string]methodsFileOperation
	if err := yaml.Unmarshal(content, &raw); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}

	methods := map[string]struct{}{
		"get": {}, "put": {}, "post": {}, "delete": {},
		"options": {}, "head": {}, "patch": {}, "trace": {},
	}

	ops := make([]methodsFileOperation, 0, len(raw))
	for key, op := range raw {
		if _, ok := methods[strings.ToLower(key)]; !ok {
			continue
		}
		op.Method = strings.ToLower(key)
		ops = append(ops, op)
	}

	return ops, nil
}

func hasDefaultErrorDetailsRef(dir string, op methodsFileOperation) bool {
	for _, response := range op.Responses {
		if response.Ref == "" {
			continue
		}
		if strings.HasSuffix(normalizePath(response.Ref), "-error-response.yaml") {
			return true
		}
		if head, err := os.ReadFile(filepath.Join(dir, response.Ref)); err == nil &&
			strings.HasPrefix(string(head), generatedHeader) {
			return true
		}
	}

	defaultResponse, ok := op.Responses["default"]
	if !ok {
		return false
	}

	if strings.HasSuffix(normalizePath(defaultResponse.Ref), "-error-response.yaml") {
		return true
	}

	for _, media := range defaultResponse.Content {
		ref := normalizePath(media.Schema.Ref)
		if strings.HasSuffix(ref, "components/error-details.yaml") {
			return true
		}
	}

	return false
}

func normalizePath(p string) string {
	return strings.ReplaceAll(p, "\\", "/")
}

type errorInfo struct {
	code    string
	message string
}

// buildErrorMapping parses the domain package and extracts error function -> error info mappings
func buildErrorMapping(domainPath string) map[string]errorInfo {
	mapping := make(map[string]errorInfo)

	fset := token.NewFileSet()
	domainFiles, err := filepath.Glob(filepath.Join(domainPath, "*.go"))

	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Error listing domain files: %v\n", err)
		os.Exit(1)
	}

	files := make([]*ast.File, 0, len(domainFiles))
	for _, filename := range domainFiles {
		if strings.HasSuffix(filename, "_test.go") {
			continue
		}

		file, err := parser.ParseFile(fset, filename, nil, parser.ParseComments)
		if err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "Error parsing %s: %v\n", filename, err)
			continue
		}
		files = append(files, file)
	}

	prefixes := extractResourcePrefixes(files)

	for _, file := range files {
		ast.Inspect(file, func(n ast.Node) bool {
			funcDecl, ok := n.(*ast.FuncDecl)
			if !ok || !strings.HasPrefix(funcDecl.Name.Name, "Err") || funcDecl.Body == nil {
				return true
			}

			for _, stmt := range funcDecl.Body.List {
				retStmt, ok := stmt.(*ast.ReturnStmt)
				if !ok {
					continue
				}

				for _, result := range retStmt.Results {
					if callExpr, ok := result.(*ast.CallExpr); ok {
						if ident, ok := callExpr.Fun.(*ast.Ident); ok && ident.Name == "newError" {
							if len(callExpr.Args) >= 2 {
								code := extractCodeArgument(callExpr.Args[0], prefixes)
								msgLit, ok := callExpr.Args[1].(*ast.BasicLit)
								if !ok || code == "" {
									continue
								}
								mapping["domain."+funcDecl.Name.Name] = errorInfo{
									code:    code,
									message: strings.Trim(msgLit.Value, `"`),
								}
							}
						}
					}
				}
			}

			return true
		})
	}

	return mapping
}

func extractResourcePrefixes(files []*ast.File) map[string]string {
	prefixes := make(map[string]string)

	for _, file := range files {
		for _, decl := range file.Decls {
			// Resource prefixes are normally const, but TokenPrefix is a var —
			// accept both, or its error codes go missing entirely.
			genDecl, ok := decl.(*ast.GenDecl)
			if !ok || (genDecl.Tok != token.CONST && genDecl.Tok != token.VAR) {
				continue
			}

			for _, spec := range genDecl.Specs {
				valueSpec, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}

				for i, name := range valueSpec.Names {
					if valueSpec.Type != nil {
						if ident, ok := valueSpec.Type.(*ast.Ident); ok && ident.Name == "ResourcePrefix" {
							if i < len(valueSpec.Values) {
								if lit, ok := valueSpec.Values[i].(*ast.BasicLit); ok {
									value := strings.Trim(lit.Value, `"`)
									prefixes[name.Name] = value
								}
							}
						}
					}
				}
			}
		}
	}

	return prefixes
}

func extractCodeArgument(arg ast.Expr, prefixes map[string]string) string {
	if lit, ok := arg.(*ast.BasicLit); ok {
		return strings.Trim(lit.Value, `"`)
	}

	if callExpr, ok := arg.(*ast.CallExpr); ok {
		if selExpr, ok := callExpr.Fun.(*ast.SelectorExpr); ok {
			if selExpr.Sel.Name == "ErrorCodePrefix" {
				if ident, ok := selExpr.X.(*ast.Ident); ok {
					prefixValue, ok := prefixes[ident.Name]
					if !ok {
						return ""
					}

					if len(callExpr.Args) > 0 {
						if suffixLit, ok := callExpr.Args[0].(*ast.BasicLit); ok {
							suffix := strings.Trim(suffixLit.Value, `"`)
							return prefixValue + "." + suffix
						}
					}
				}
			}
		}
	}

	return ""
}

type serviceMethod struct {
	interfaceName string
	methodName    string
	errorFuncs    []string
}

// boundaryErrors are reachable on every operation no matter what the service
// raises: domainErrorDetails in internal/api falls back to domain.ErrInternal
// for anything that is not a domain.Error, so a storage or library failure
// surfaces as `internal` on any endpoint. The service-level analysis cannot see
// that — it is a property of the HTTP boundary — so it is added here.
var boundaryErrors = []string{"domain.ErrInternal"}

// transportErrors are raised by OgenErrorHandler for a request that never
// reaches a handler at all, so no walk of the handler call graph can see them:
// a request whose params or body will not decode is rejected before dispatch,
// as req.invalid.
//
// Omitting one is not cosmetic: the generated client discriminates the error
// response on `code`, so a code missing from an operation's oneOf makes a real
// response fail to decode instead of surfacing as the error it is.
//
// Unlike boundaryErrors these are added per operation rather than per service
// method, because they are the transport's to raise, not the service's. Folding
// them into the service sets would report every hand-written "errors:" comment
// as drifted for omitting something no service can return.
var transportErrors = []string{
	"domain.ErrRequestInvalid",
}

// securityErrors join transportErrors for operations that declare a security
// requirement: the generated middleware rejects a failed one before dispatch,
// as auth.unauthorized. A security handler that cannot introspect the
// credential (the token or key store failed) answers with the status of the
// fault instead (OgenErrorHandler): unavailable, not_implemented, or internal
// for the rest. An operation with `security: []` — the health probes,
// the pre-authentication flow steps — has no requirement to fail, so listing
// these codes there would advertise answers it cannot give. Over-advertising is
// harmless to decode, but it costs the typed models the precision that makes
// them worth generating.
//
// A handler that authenticates by hand still contributes the code through the
// call-graph walk, so gating here only drops the transport's contribution.
var securityErrors = []string{
	"domain.ErrAuthUnauthorized",
	"domain.ErrInternal",
	"domain.ErrNotImplemented",
	"domain.ErrUnavailable",
	// A cell that cannot ask the platform about a platform credential in
	// time answers 503 platform.unavailable (ADR 103 §6).
	"domain.ErrPlatformUnavailable",
}

// csrfErrors join for operations the session cookie may authenticate that
// change state: the security handler refuses a cross-site one, or one without
// the session's X-Zitadel-CSRF token, before dispatch (ADR 053 §5).
var csrfErrors = []string{
	"domain.ErrAuthCSRFInvalid",
}

// personTokenErrors join for operations that take a token issued for a
// person: the security handler refuses one that lacks a scope the operation
// names, before dispatch (ADR 036, amendment of 2026-11-25).
var personTokenErrors = []string{
	"domain.ErrAuthScopeInsufficient",
}

// routingErrors join for every operation one side of a deployment with
// cells serves (ADR 103 §8): a server of the other side, or a cell asked
// about another cell's project, answers it 421 before dispatch, saying who
// serves it.
var routingErrors = []string{
	"domain.ErrCellMisdirected",
}

// servedEverywhere are the operations every server serves, whatever its
// role: the health probes.
var servedEverywhere = map[string]bool{
	"getLive":  true,
	"getReady": true,
}

// projectOnPathErrors join for operations that name their project in the
// path and take a credential a project seals: the security handler refuses
// one of another project before dispatch (ADR 103 §5).
var projectOnPathErrors = []string{
	"domain.ErrAuthProjectMismatch",
}

// bodyErrors join for operations that read a body: OgenErrorHandler refuses one
// that is longer than the server takes, before dispatch.
var bodyErrors = []string{
	"domain.ErrRequestTooLarge",
}

// acceptsBearer reports whether the operation lists the oauth2 scheme among
// its security requirements.
func acceptsBearer(op methodsFileOperation) bool {
	if op.Security == nil {
		return false
	}
	for _, requirement := range *op.Security {
		if _, ok := requirement["oauth2"]; ok {
			return true
		}
	}
	return false
}

// acceptsSessionCookie reports whether the operation lists the sessionCookie
// scheme among its security requirements.
func acceptsSessionCookie(op methodsFileOperation) bool {
	if op.Security == nil {
		return false
	}
	for _, requirement := range *op.Security {
		if _, ok := requirement["sessionCookie"]; ok {
			return true
		}
	}
	return false
}

// remappedErrors are domain sentinels that errorResponse answers under another
// code on every operation, so no operation's union lists them. Each one's
// public code is a transport error, already in every union. gen_error_schemas
// still writes their schema, as it does for every domain code.
var remappedErrors = []string{
	// Attributes failing the user schema answer req.invalid, the way request
	// validation answers a malformed body.
	"domain.ErrUserAttributesInvalid",
	// A finished invitation answers inv.not_found, so its state stays hidden.
	"domain.ErrInvitationNotPending",
}

// operationStatuses names the codes an operation's handler answers with a status
// of its own, which the server-wide mapping does not say.
var operationStatuses = map[string]map[string]int{
	// A connection the server could not sign in with is the author's mistake
	// here, and a server fault at sign-in.
	"publishConnection": {"conn.endpoints_partial": http.StatusBadRequest},
}

// responseStatus is the status an operation answers a code with.
func responseStatus(statuses map[string]int, operationID, code string) int {
	if status, ok := operationStatuses[operationID][code]; ok {
		return status
	}
	return errorstatus.For(statuses, code)
}

// unusedStatusError reports each operationStatuses entry that no operation and
// code matched, keyed "<operationId> <code>" in used, or nil when all did. Such
// an entry is left behind by a rename, and its code moves back without a word.
func unusedStatusError(used map[string]bool) error {
	var unused []string
	for operationID, codes := range operationStatuses {
		for code := range codes {
			if key := operationID + " " + code; !used[key] {
				unused = append(unused, key)
			}
		}
	}
	if len(unused) == 0 {
		return nil
	}
	slices.Sort(unused)
	return fmt.Errorf("operationStatuses entries match no operation and code: %s", strings.Join(unused, ", "))
}

// operationExcludedErrors drops internal sentinels from the generated default
// error union when the API handler intentionally remaps them to a different
// public code before the response is written.
var operationExcludedErrors = map[string][]string{
	// Self-access operations answer any refused session as auth.unauthorized
	// (requireSelf, #553).
	"getMyUser":           {"domain.ErrSessionTokenInvalid"},
	"updateMyUser":        {"domain.ErrSessionTokenInvalid"},
	"getMyUserSchema":     {"domain.ErrSessionTokenInvalid"},
	"listMyTeams":         {"domain.ErrSessionTokenInvalid"},
	"listMyPasskeys":      {"domain.ErrSessionTokenInvalid"},
	"listMyIdentityLinks": {"domain.ErrSessionTokenInvalid"},
	"getMyPasswordState":  {"domain.ErrSessionTokenInvalid"},
	"listMyProjects":      {"domain.ErrSessionTokenInvalid"},
	// requirePrincipalRead turns a resolver miss on the principal's home
	// project into user.permission_denied; only server faults pass through
	// unchanged.
	"getRoleAssignment":    {"domain.ErrUserNotFound"},
	"queryRoleAssignments": {"domain.ErrUserNotFound"},
	// The invitation's adapter turns EnsureUserGrant's relation guard into
	// domain.ErrInternal, as create already validated the stored relation, and
	// an inactive accepting user into auth.unauthorized.
	"acceptInvitation": {"domain.ErrRoleAssignmentInvalid", "domain.ErrRoleAssignmentPrincipalNotFound"},
	// The flow engine catches a stale parked SSO row with errors.Is and renders
	// the step; the analysis cannot see that check prune the error. The SSO
	// resolver turns a user schema the project does not hold into
	// domain.ErrInternal (storedUserSchemaMatches), so sch.not_found never
	// reaches the response. A closed sign-up renders the step too, with
	// error.sso_creation_disabled.
	// The analysis follows UserAction.Apply to every action, so it also picks
	// up the errors of removing a passkey and ending sessions, which no flow
	// runs.
	"getFlowStep": {"domain.ErrJSONSchemaNotFound", "domain.ErrSSOStateInvalid", "domain.ErrSignUpClosed", "domain.ErrUserPasskeyNotFound", "domain.ErrUserSignInRequired"},
	// All are consumed in the state machine's sso branch: a missing
	// connection becomes flow.invalid_action, an unavailable provider
	// re-renders the step with error.sso_unavailable, and a parked row that is
	// gone renders the step again. sch.not_found is remapped as for
	// getFlowStep.
	"submitFlowStep": {"domain.ErrFlowSSOUnavailable", "domain.ErrIDPConnectionNotFound", "domain.ErrJSONSchemaNotFound", "domain.ErrSSOStateInvalid", "domain.ErrUserPasskeyNotFound", "domain.ErrUserSignInRequired"},
	// An administrator's removal asks for no proof; the analysis follows
	// DeletePasskeyUserAction.Apply into the user's own checks.
	"deleteUserPasskey": {"domain.ErrAuthAttemptUnmetAuthenticationRequirements", "domain.ErrUserSignInRequired"},
	// The identifier lookup of the flow path turns a bound user schema the
	// project does not hold into domain.ErrInternal (resolveIdentifier), so
	// sch.not_found never reaches the response.
	"verifyAuthAttemptChallenge": {"domain.ErrJSONSchemaNotFound"},
	// sch.not_found is remapped as for verifyAuthAttemptChallenge.
	"completeUserPasskeyRegistration": {"domain.ErrJSONSchemaNotFound"},
	// Create and revise run the engine's connection parse after the schema
	// check. The schema already refuses a missing protocol block, scopes
	// without openid, and a cleartext endpoint as req.invalid, so only the
	// parse's own rule, the partial endpoint block, reaches the caller; any
	// other parse refusal is reported as req.invalid.
	"publishConnection": {
		"domain.ErrIDPEndpointCleartext",
		"domain.ErrIDPProtocolBlockMissing",
		"domain.ErrIDPScopesMissingOpenID",
	},
	// A new flow has no parked SSO row, so the collection step's prefill
	// returns before it reads the attempt's row or a connection. A
	// session_token that introspection rejects is refused as req.invalid
	// (provenSessionID), so tkn.revoked never reaches the response. The live
	// session check turns a missing revision of the definition's user schema,
	// which the flow resolved a moment earlier, into domain.ErrInternal
	// (sessionMayAnswer).
	"createFlow": {
		"domain.ErrAuthAttemptNotFound",
		"domain.ErrFlowRestartRequired",
		"domain.ErrIDPConnectionNotFound",
		"domain.ErrIDPEndpointCleartext",
		"domain.ErrIDPEndpointsPartial",
		"domain.ErrIDPProtocolBlockMissing",
		"domain.ErrIDPScopesMissingOpenID",
		"domain.ErrJSONSchemaNotFound",
		"domain.ErrTokenRevoked",
	},
	// A session_token that introspection rejects is refused as
	// att.invalid_request (provenSessionID), so the token's own codes never
	// reach the response.
	"createAuthAttempt": {
		"domain.ErrEncryptionKeyNotFound",
		"domain.ErrInvalidToken",
		"domain.ErrTokenRevoked",
	},
}

// methodErrorsFromAnalysis adapts the inferred error sets to the shape the
// generation loop consumes.
func methodErrorsFromAnalysis(analyzed map[string]erroranalysis.Method) map[string]serviceMethod {
	out := make(map[string]serviceMethod, len(analyzed))
	for key, m := range analyzed {
		if m.Unimplemented {
			fmt.Printf("⚠️  %s has no implementation to analyze\n", key)
			continue
		}

		codes := slices.Clone(m.Errors)
		for _, code := range boundaryErrors {
			if !slices.Contains(codes, code) {
				codes = append(codes, code)
			}
		}
		sort.Strings(codes)

		out[key] = serviceMethod{
			interfaceName: m.Interface,
			methodName:    m.Name,
			errorFuncs:    codes,
		}
	}
	return out
}

// reportCommentDrift prints where a hand-written "errors:" doc comment no
// longer matches what the implementation can actually return. The comments are
// advisory now, so this is a nudge to fix (or delete) them — not a failure.
func reportCommentDrift(declared, inferred map[string]serviceMethod) {
	keys := make([]string, 0, len(declared))
	for key := range declared {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	drifted := 0
	for _, key := range keys {
		want := declared[key].errorFuncs
		analyzed, ok := inferred[key]
		if !ok {
			// Skipped as unimplemented, so there is no inferred set to compare
			// against — reporting every declared code as unreturnable here would
			// only teach the reader to distrust the report.
			fmt.Printf("ℹ️  %s: not analyzed, doc comment not checked\n", key)
			continue
		}
		got := analyzed.errorFuncs

		var missing, extra []string
		for _, code := range want {
			if !slices.Contains(got, code) {
				extra = append(extra, code)
			}
		}
		for _, code := range got {
			if !slices.Contains(want, code) {
				missing = append(missing, code)
			}
		}
		if len(missing) == 0 && len(extra) == 0 {
			continue
		}

		drifted++
		fmt.Printf("⚠️  %s: doc comment is out of date\n", key)
		if len(missing) > 0 {
			fmt.Printf("      code returns but comment omits: %s\n", strings.Join(missing, ", "))
		}
		if len(extra) > 0 {
			fmt.Printf("      comment claims but code cannot return: %s\n", strings.Join(extra, ", "))
		}
	}

	if drifted > 0 {
		fmt.Printf("💡 %d service method comment(s) drifted; the spec follows the code\n", drifted)
	}
}

// parseAllServiceFiles scans all .go files in the service directory and extracts
// service interface methods with error documentation.
func parseAllServiceFiles(servicePath string) map[string]serviceMethod {
	allMethods := make(map[string]serviceMethod)

	files, err := filepath.Glob(filepath.Join(servicePath, "*.go"))
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Error listing service files: %v\n", err)
		os.Exit(1)
	}

	errorPattern := regexp.MustCompile(`errors:\s*(.+)`)

	for _, filename := range files {
		if strings.HasSuffix(filename, "_test.go") {
			continue
		}

		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, filename, nil, parser.ParseComments)
		if err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "Error parsing %s: %v\n", filename, err)
			continue
		}

		ast.Inspect(file, func(n ast.Node) bool {
			typeSpec, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}

			iface, ok := typeSpec.Type.(*ast.InterfaceType)
			if !ok || !strings.HasSuffix(typeSpec.Name.Name, "Service") {
				return true
			}

			interfaceName := typeSpec.Name.Name

			for _, method := range iface.Methods.List {
				if len(method.Names) == 0 || method.Doc == nil {
					continue
				}

				methodName := method.Names[0].Name

				for _, comment := range method.Doc.List {
					if matches := errorPattern.FindStringSubmatch(comment.Text); len(matches) > 1 {
						var errs []string
						for e := range strings.SplitSeq(matches[1], ",") {
							errs = append(errs, strings.TrimSpace(e))
						}

						key := interfaceName + "." + methodName
						allMethods[key] = serviceMethod{
							interfaceName: interfaceName,
							methodName:    methodName,
							errorFuncs:    errs,
						}
						break
					}
				}
			}

			return true
		})
	}

	return allMethods
}
