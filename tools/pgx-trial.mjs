// Disposable PGX-PREVIEW-1 runner. Output is numeric measurements, trace IDs
// and fixed labels only. Never log a Playwright error or a full request.
import { createRequire } from "node:module";
import { readFileSync } from "node:fs";
const { chromium } = createRequire(process.env.PW_PACKAGE || new URL("../e2e/package.json",import.meta.url))("@playwright/test");
const cf=process.env.PR==="4025";
const origin=cf?"https://nextgen-cf-pr-4025.zitadel.workers.dev":"https://cloud-git-codex-pgx-preview-1-zitadel.vercel.app";
const account=JSON.parse(readFileSync(process.env.PREVIEW_ADMIN_FILE));
const wasmKey=cf?readFileSync(process.env.BENCHMARK_TOKEN_FILE,"utf8").trim():"";
const access=cf?{"CF-Access-Client-Id":process.env.CF_ACCESS_CLIENT_ID,"CF-Access-Client-Secret":process.env.CF_ACCESS_CLIENT_SECRET}:{};
const browser=await chromium.launch({headless:true});
const report=(row)=>console.log("PGXRESULT "+JSON.stringify(row));
const safe=(v,pattern)=>pattern.test(v||"")?v:null;
const stageNames=["start","identifier","password","exchange"];
const read=async(engine,mode,pair)=>{
 const ctx=await browser.newContext({serviceWorkers:"block"});
 let stage="open", status=0, steps=[], logout=false, project=false, signed=false, boot=0;
 const start=Date.now();
 try {
 if(engine==="wasm")await ctx.addCookies([{name:"__Host-ng4025",value:wasmKey,url:origin+"/",httpOnly:true,secure:true,sameSite:"Strict"}]);
 await ctx.route("**/*",async route=>{
  const req=route.request();
  if(new URL(req.url()).origin!==origin) return route.abort();
  const headers={...req.headers(),...access,"X-Pgx-Mode":mode};
  return route.continue({headers});
 });
 const page=await ctx.newPage();
 page.setDefaultTimeout(42000);
 let collect=true;
 page.on("response",r=>{
  if(!collect)return;
  const path=new URL(r.url()).pathname, h=r.headers();
  const timings=h["x-nextgen-wasm-timing"]||"";
  if(timings.includes("boot;"))boot++;
  if(r.request().method()!=="POST")return;
  const op=path==="/api/v1/flows"?"start":/^\/api\/v1\/flows\/[^/]+\/submit$/.test(path)?"submit":path==="/api/v1/sessions/exchange"?"exchange":null;
  if(!op)return;
  const stats={};
  try{
   const x=JSON.parse(h["x-pgx-trace"]);
   for(const key of ["q","qn","qerr","prep","prepn","preperr","tx","txn","acq","acqn","conn","connn","connerr","verify","verifyn","upgrade","app","exec","cache_describe","unmarked","cold"]){
    if(Number.isSafeInteger(x[key]))stats[key]=x[key];
   }
  }catch{}
  steps.push({op,status:r.status(),engine:cf?(h["x-nextgen-engine"]==="wasm"?"wasm":"container"):"vercel",...stats,
   wall:Number(h["x-nextgen-wall"])||null,trace:safe(h["x-nextgen-trace"],/^[a-f0-9]{32}$/),span:safe(h["x-nextgen-span"],/^[a-f0-9]{16}$/),
   request:safe(h["x-vercel-id"],/^[a-z0-9:-]{10,120}$/i),placement:safe(h["cf-placement"],/^[a-zA-Z0-9_+.-]{1,60}$/),
   colo:safe(h["cf-ray"]?.split("-").at(-1),/^[A-Z]{3}$/),pg:Number(timings.match(/pg;dur=(\d+)/)?.[1])||null,hash:Number(timings.match(/hash;dur=(\d+)/)?.[1])||null,boot:timings.includes("boot;")});
 });
 const res=await page.goto(origin+"/console/",{waitUntil:"domcontentloaded",timeout:60000});
 status=res.status();
 if(!res.ok()||new URL(page.url()).origin!==origin || (cf&&!res.headers()["x-nextgen-release"]?.startsWith(process.env.TRIAL_SHA+"-")))throw Error();
 stage="email";
 const email=page.getByLabel("Email",{exact:true}).or(page.locator("input[type=email]")).first();
 await email.waitFor({state:"visible"});
 if(new URL(page.url()).origin!==origin)throw Error();
 await email.fill(account.email);
 await page.getByRole("button",{name:"Continue",exact:true}).click();
 stage="password";
 const password=page.locator("input[type=password]").first();
 await password.waitFor({state:"visible"});
 if(new URL(page.url()).origin!==origin)throw Error();
 await password.fill(account.password);
 await page.getByRole("button",{name:"Sign in",exact:true}).click();
 stage="account";
 const menu=page.getByRole("button",{name:/^Account:/});
 await menu.waitFor({state:"visible"});
 signed=true;collect=false;
 stage="project";
 const check=()=>page.evaluate(async()=>{const res=await fetch("/api/v1/users/me/projects",{redirect:"manual",cache:"no-store"});await res.arrayBuffer();return res.status;});
 project=await check()===200;
 stage="logout";await menu.click();await page.getByRole("menuitem",{name:"Log out"}).click();await email.waitFor({state:"visible"});
 logout=await check()===401;
 stage="validation";
 if(!project||!logout||steps.map(s=>s.op).join(",")!=="start,submit,submit,exchange"||steps.some((s,i)=>s.status!==[201,200,200,200][i]||s.engine!==engine||!(s[mode]>0)||!s.app||!!s.unmarked||(cf&&!(s.wall&&s.trace&&s.span)))||!steps[2].verifyn)throw Error();
 stage="ok";
 }catch{}finally{await ctx.close()}
 report({engine,mode,pair,start,stage,status,signed,project,logout,boot,steps});
 return stage==="ok";
};
try{
 const n=Number(process.env.PAIRS??30),first=Number(process.env.FIRST_PAIR??0),bad={};
 for(let pair=first;pair<=n;pair++){
  const engines=cf?["container","wasm"]:["vercel"];
  if(pair%2)engines.reverse();
  for(const engine of engines){
   if(bad[engine]>=2)continue;
   const modes=["cache_describe","exec"];
   if(pair%2===0&&pair!==0)modes.reverse();
   for(const mode of modes){
    const ok=await read(engine,mode,pair);
    if(!ok){bad[engine]=(bad[engine]||0)+1;if(bad[engine]>=2)break;}
   }
  }
 }
 if(Object.keys(bad).length)process.exitCode=1;
}finally{await browser.close()}
