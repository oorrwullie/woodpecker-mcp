import test from "node:test";
import assert from "node:assert/strict";
import worker from "./worker.mjs";
const env={WOODPECKER_SITE_OWNER_ID:"fixture-owner"};
function call(method,params,owner,config=env){
 const headers={"content-type":"application/json"};
 if(owner)headers["oai-authenticated-user-id"]=owner;
 return worker.fetch(new Request("https://fixture.invalid/mcp",{method:"POST",headers,body:JSON.stringify({jsonrpc:"2.0",id:1,method,params})}),config);
}
test("discovery exposes eleven bounded tools",async()=>{
 const response=await call("tools/list");
 const body=await response.json();
 assert.equal(body.result.tools.length,11);
 assert.ok(body.result.tools.every(t=>t.inputSchema.additionalProperties===false));
});
test("anonymous and foreign identities rejected",async()=>{
 for(const owner of [undefined,"foreign"]){
  const response=await call("tools/call",{name:"woodpecker_health"},owner);
  assert.equal(response.status,403);
 }
});
test("unknown tools and injected arguments rejected",async()=>{
 for(const params of [{name:"delete_pipeline"},{name:"woodpecker_pipeline",arguments:{repo:1,pipeline:8,url:"https://evil.invalid"}},{name:"woodpecker_logs",arguments:{repo:1,pipeline:8,step:-1}}]){
  const response=await call("tools/call",params,"fixture-owner");
  assert.equal((await response.json()).error.code,-32602);
 }
});
test("missing gateway configuration fails closed",async()=>{
 const response=await call("tools/call",{name:"woodpecker_health"},"fixture-owner");
 assert.equal((await response.json()).result.isError,true);
});

test("CI operations forward only fixed POST paths and never retry",async(t)=>{
 const config={...env,WOODPECKER_GATEWAY_URL:"https://gateway.invalid/",WOODPECKER_GATEWAY_TOKEN:"a".repeat(32)};
 const requests=[];
 t.mock.method(globalThis,"fetch",async(url,options)=>{
  requests.push([url.href,options.method,options.body,options.redirect]);
  return new Response('{"number":9007199254740993}');
 });
 for(const [name,args,path] of [
  ["woodpecker_trigger",{repo:1},"/repos/1/pipelines/trigger"],
  ["woodpecker_retry",{repo:1,pipeline:8},"/repos/1/pipelines/8/retry"],
  ["woodpecker_cancel",{repo:1,pipeline:8},"/repos/1/pipelines/8/cancel"]
 ]){
  const response=await call("tools/call",{name,arguments:args},"fixture-owner",config);
  const body=await response.json();
  assert.equal(body.result.content[0].text,'{"number":9007199254740993}');
  assert.deepEqual(requests.at(-1),["https://gateway.invalid"+path,"POST",undefined,"error"]);
 }
 assert.equal(requests.length,3);
 const response=await call("tools/call",{name:"woodpecker_trigger",arguments:{repo:1,branch:"unapproved"}},"fixture-owner",config);
 assert.equal((await response.json()).error.code,-32602);
 assert.equal(requests.length,3);
});
test("uncertain mutation requires reconciliation, not an automatic retry",async(t)=>{
 const config={...env,WOODPECKER_GATEWAY_URL:"https://gateway.invalid/",WOODPECKER_GATEWAY_TOKEN:"a".repeat(32)};
 let count=0;
 t.mock.method(globalThis,"fetch",async()=>{count++;throw Error("timeout")});
 const response=await call("tools/call",{name:"woodpecker_retry",arguments:{repo:1,pipeline:8}},"fixture-owner",config);
 assert.match((await response.json()).result.content[0].text,/inspect pipelines before retrying/);
 assert.equal(count,1);
});
