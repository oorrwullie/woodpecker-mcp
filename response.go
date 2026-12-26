package main

import (
 "encoding/json"
 "regexp"
 "strings"
)

type step struct {
 ID int64 `json:"id"`
 Name string `json:"name"`
 State string `json:"state"`
 ExitCode int `json:"exit_code"`
 Started int64 `json:"started"`
 Finished int64 `json:"finished"`
}
type workflow struct {
 ID int64 `json:"id"`
 Name string `json:"name"`
 State string `json:"state"`
 Children []step `json:"children"`
}
type pipeline struct {
 Number int64 `json:"number"`
 Status string `json:"status"`
 Commit string `json:"commit"`
 Branch string `json:"branch"`
 Event string `json:"event"`
 Started int64 `json:"started"`
 Finished int64 `json:"finished"`
 Workflows []workflow `json:"workflows,omitempty"`
}
type logEntry struct {
 Data []byte `json:"data"`
 Type int `json:"type"`
}
var sensitiveLine=regexp.MustCompile("(?i)(authorization|bearer |password|passwd|secret|token|private.key|postgres(?:ql)?://|https?://[^ /]+:[^ /]+@)")

func (g *gateway) project(endpoint string,body []byte)([]byte,error){
 var value any
 switch {
 case strings.Contains(endpoint,"/logs/"):
  var entries []logEntry
  if err:=json.Unmarshal(body,&entries);err!=nil{return nil,err}
  var b strings.Builder
  for _,e:=range entries{
   if e.Type==0||e.Type==1 {b.Write(e.Data)}
  }
  raw:=b.String()
  for _,s:=range []string{g.upstreamToken,g.accessToken}{raw=strings.ReplaceAll(raw,s,"[REDACTED]")}
  lines:=strings.Split(raw,"\n")
  for i,line:=range lines{if sensitiveLine.MatchString(line){lines[i]="[REDACTED SENSITIVE LINE]"}}
  raw=strings.Join(lines,"\n")
  truncated:=len(raw)>32768
  if truncated{raw=raw[len(raw)-32768:]}
  value=struct{Text string `json:"text"`;Truncated bool `json:"truncated"`}{raw,truncated}
 case strings.HasSuffix(endpoint,"/pipelines"):
  var p []pipeline
  if err:=json.Unmarshal(body,&p);err!=nil{return nil,err};value=p
 case strings.Contains(endpoint,"/pipelines/"):
  var p pipeline
  if err:=json.Unmarshal(body,&p);err!=nil{return nil,err};value=p
 default:
  var p struct{Version string `json:"version,omitempty"`;Status string `json:"status,omitempty"`}
  if err:=json.Unmarshal(body,&p);err!=nil{return nil,err};value=p
 }
 return json.Marshal(value)
}
