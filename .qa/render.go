package main
import("html/template"; "os"; "path/filepath"; "strings")
func main(){
 t:=template.New("").Funcs(template.FuncMap{"i18n":func(s string)string{for k,v:=range map[string]string{"username":"用户名","password":"密码","login":"登录","protocol":"协议","remark":"备注","enable":"启用","copy":"复制","close":"关闭"}{if k==s{return v}};return s}})
 filepath.Walk("web/html",func(path string, fi os.FileInfo, e error)error{if strings.HasSuffix(path,".html"){template.Must(t.ParseFiles(path))};return e})
 for k,url:=range map[string]string{"index":"xui/","inbounds":"xui/inbounds","setting":"xui/setting","vpn":"xui/vpn","login":""}{
 f,e:=os.Create(".qa/"+k+".html");if e!=nil{panic(e)}
 if e=t.ExecuteTemplate(f,k+".html",map[string]string{"base_path":"/demo/","cur_ver":"1","title":"登录","request_uri":"/demo/"+url});e!=nil{panic(e)};f.Close()
 }
}
