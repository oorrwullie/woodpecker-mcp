import test from "node:test";
import assert from "node:assert/strict";
import worker from "./worker.mjs";
const env={WOODPECKER_SITE_OWNER_ID:"fixture-owner"};
function call(method,params,owner){
 const headers={"content-type":"application/json"};
 if(owner)headers["oai-authenticated-user-id"]=owner;
 return worker.fetch(new Request("https://fixture.invalid/mcp",{method:"POST",headers,body:JSON.stringify({jsonrpc:"2.0",id:1,method,params})}),env);
}
test("discovery exposes five read-only tools",async()=>{
 const response=await call("tools/list");
 const body=await response.json();
 assert.equal(body.result.tools.length,5);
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
