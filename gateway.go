package main

import (
 "crypto/subtle"
 "encoding/json"
 "fmt"
 "io"
 "net/http"
 "net/url"
 "strconv"
 "strings"
 "time"
)

const maxBody = 2 << 20

type gateway struct {
 base *url.URL
 upstreamToken, accessToken string
 repos map[int]bool
 client *http.Client
}

func newGateway(base, upstreamToken, accessToken string, repos map[int]bool) (*gateway,error) {
 u,err:=url.Parse(base)
 if err!=nil || u.Host=="" || (u.Scheme!="http" && u.Scheme!="https") || u.User!=nil || u.RawQuery!="" || u.Fragment!="" || (u.Path!="" && u.Path!="/") || upstreamToken=="" || len(accessToken)<32 || upstreamToken==accessToken || len(repos)==0 {
  return nil,fmt.Errorf("invalid gateway configuration")
 }
 return &gateway{u,upstreamToken,accessToken,repos,&http.Client{Timeout:15*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}},nil
}

func positive(s string)(int,bool){
 n,e:=strconv.Atoi(s)
 return n,e==nil && n>0 && strconv.Itoa(n)==s
}

func (g *gateway) ServeHTTP(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 w.Header().Set("X-Content-Type-Options","nosniff")
 if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")),[]byte("Bearer "+g.accessToken))!=1 {http.Error(w,"unauthorized",401);return}
 if r.Method!=http.MethodGet {http.Error(w,"method not allowed",405);return}
 if r.URL.RawQuery!="" {http.Error(w,"query not supported",400);return}
 parts:=strings.Split(strings.TrimPrefix(r.URL.Path,"/"),"/")
 var endpoint string
 switch {
 case r.URL.Path=="/health": endpoint="/api/healthz"
 case r.URL.Path=="/version": endpoint="/api/version"
 case len(parts)>=3 && parts[0]=="repos":
  repo,ok:=positive(parts[1]);if !ok || !g.repos[repo]{http.NotFound(w,r);return}
  prefix:=fmt.Sprintf("/api/repos/%d",repo)
  switch {
  case len(parts)==3 && parts[2]=="pipelines": endpoint=prefix+"/pipelines"
  case len(parts)==4 && parts[2]=="pipelines":
   n,ok:=positive(parts[3]);if !ok{http.NotFound(w,r);return};endpoint=fmt.Sprintf("%s/pipelines/%d",prefix,n)
  case len(parts)==5 && parts[2]=="logs":
   n,ok:=positive(parts[3]);step,valid:=positive(parts[4]);if !ok||!valid{http.NotFound(w,r);return};endpoint=fmt.Sprintf("%s/logs/%d/%d",prefix,n,step)
  default:http.NotFound(w,r);return
  }
 default:http.NotFound(w,r);return
 }
 u:=*g.base;u.Path=endpoint
 if strings.HasSuffix(endpoint,"/pipelines"){u.RawQuery="page=1&perPage=20"}
 req,err:=http.NewRequestWithContext(r.Context(),http.MethodGet,u.String(),nil)
 if err!=nil{http.Error(w,"upstream request failed",502);return}
 req.Header.Set("Authorization","Bearer "+g.upstreamToken)
 resp,err:=g.client.Do(req)
 if err!=nil{http.Error(w,"upstream unavailable",502);return}
 defer resp.Body.Close()
 if resp.StatusCode!=200{http.Error(w,fmt.Sprintf("upstream status %d",resp.StatusCode),502);return}
 body,err:=io.ReadAll(io.LimitReader(resp.Body,maxBody+1))
 if err!=nil||len(body)>maxBody{http.Error(w,"upstream response exceeds limit or failed",502);return}
 // Never return configured credentials, even if accidentally echoed upstream.
 for _,secret:=range []string{g.upstreamToken,g.accessToken}{
  body=[]byte(strings.ReplaceAll(string(body),secret,"[REDACTED]"))
 }
 body,err=g.project(endpoint,body)
 if err!=nil || !json.Valid(body){http.Error(w,"unexpected upstream response",502);return}
 w.Header().Set("Content-Type","application/json")
 _,_=w.Write(body)
}
