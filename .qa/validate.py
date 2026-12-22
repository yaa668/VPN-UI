from pathlib import Path
import re,os,json,sys
from playwright.sync_api import sync_playwright
from urllib.parse import urlsplit
base=Path('.qa')
pages={'/':'login','/xui/':'index','/xui/inbounds':'inbounds','/xui/vpn':'vpn','/xui/setting':'setting'}
def render(page,url):
 return (base/(page+'.html')).read_text()
def inbound(i,proto):
 return dict(id=i,userId=1,up=325611800*i,down=1423890000*i,total=0,remark=['香港 · 主线路','移动接入','办公网络','测试节点','新加坡','备用线路','代理入口','HTTP 服务'][i-1],enable=i%4!=0,expiryTime=0,listen='',port=1000+i,protocol=proto,settings=json.dumps({"clients":[{"id":"test-user","password":"example"}],"accounts":[{"user":"test","pass":"example"}],"username":"user","passwordSet":True}),streamSettings='{"network":"tcp"}',sniffing='{}',tag='inbound-'+str(i))
stat=dict(cpu=23.54,mem=dict(current=782625352,total=1756321000),swap=dict(current=33000000,total=4100000000),disk=dict(current=13943337000,total=40594232000),xray=dict(state='running',version='26.11.9',errorMsg=''),tcpCount=1236,udpCount=287,uptime=68886,loads=[.27,.11,.09],netIO=dict(up=2123440,down=17173968),netTraffic=dict(sent=21120897647,recv=32534986234))
data={'/server/status':stat,'/server/getXrayVersion':['v26.11.9','v26.7.8'],'/xui/inbound/list':[inbound(i+1,proto) for i,proto in enumerate(['shadowsocks','l2tp','ikev2','vmess','vless','trojan','socks','http'])],'/xui/setting/all':dict(webListen='',webPort=2053,webBasePath='/demo/',xrayTemplateConfig='{\n "policy": {}\n}'),'/xui/vpn/api/settings/get':dict(serverHost='vpn.example.com',serverId='vpn.example.com'),'/xui/vpn/api/status':dict(l2tpEnabled=True,ipsecRequired=False,xl2tpdRequired=True,xl2tpdActive=True,wanInterface='eth0',pppDeviceReady=True,ipForwardEnabled=True,l2tpNatRequired=True,l2tpNatReady=True,forwardRulesReady=True)}
posts=[]
errors=[]
def route(r):
 path=urlsplit(r.request.url).path
 url=path[5:]
 if url in pages:return r.fulfill(content_type='text/html; charset=utf-8',body=render(pages[url],path))
 if url.startswith('/assets/'):
  f=Path('web'+url)
  if not f.exists():f=base/f
  return r.fulfill(path=str(f))
 if r.request.method=='POST':
  posts.append(url)
  return r.fulfill(json=dict(success=True,msg='',obj=data.get(url,{})))
 r.abort()
def setup(p,w,h):
 b=p.chromium.launch(executable_path='/usr/bin/google-chrome',headless=True,args=['--no-sandbox','--disable-dev-shm-usage'])
 t=b.new_page(viewport=dict(width=w,height=h),locale="zh-CN")
 t.route('**/*',route);t.on('pageerror',lambda e:errors.append(str(e)))
 t.set_default_timeout(3000)
 return b,t
def visit(t,page,skin='blue'):
 url='http://panel.local/demo'+next(u for u,v in pages.items() if v==page)
 t.add_init_script('localStorage.setItem("vpn-ui.appearance.v1","'+skin+'")')
 t.goto(url); t.wait_for_timeout(430)
import io,base64
from PIL import Image
def snap(t,name):
 im=Image.open(io.BytesIO(t.screenshot(full_page=True))).convert('RGB')
 im.thumbnail((1000,1170))
 stream=io.BytesIO()
 im.save(stream,format='JPEG',quality=77,optimize=True)
 enc=base64.b64encode(stream.getvalue()).decode()
 for i in range(0,len(enc),2304):
  print('SHOT'+name+' '+enc[i:i+2304])
 print(name,t.evaluate('[document.documentElement.clientWidth,document.documentElement.scrollWidth,document.body.scrollHeight,document.querySelectorAll(".theme-option").length]'),errors[:3],posts[-2:])
def pick(t,skin):
 t.locator('.theme-trigger').click()
 t.locator('.theme-option[data-skin='+skin+']').click()
 assert t.evaluate("document.documentElement.dataset.preference")==skin
with sync_playwright() as p:
 b,t=setup(p,1366,820)
 t.goto('http://panel.local/demo/')
 t.wait_for_timeout(400)
 snap(t,'login')
 t.locator('input').first.fill('sample')
 for skin in ['violet','orange','silver','green','dark','blue','auto']:
  pick(t,skin)
 assert t.locator('input').first.input_value()=='sample'
 assert not posts
 t.emulate_media(color_scheme='dark')
 t.wait_for_timeout(240)
 assert t.evaluate("document.documentElement.dataset.skin")=='dark'
 t.reload();t.wait_for_timeout(300)
 assert t.evaluate("document.documentElement.dataset.skin")=='dark'
 pick(t,'blue')
 t.goto('http://panel.local/demo/xui/')
 t.wait_for_timeout(540)
 t.locator('.theme-trigger').click()
 snap(t,'picker')
 t.keyboard.press('Escape')
 assert not t.locator('.theme-panel').is_visible()
 snap(t,'home')
 pick(t,'dark')
 t.wait_for_timeout(360)
 assert t.locator('#sider').bounding_box()['width']==222
 snap(t,'night')
 assert t.locator('.resource .ant-progress-text').first.evaluate('el=>getComputedStyle(el).color')=='rgb(242, 246, 255)'
 assert t.locator('.ant-progress-circle-trail').first.evaluate('el=>getComputedStyle(el).stroke')=='rgb(44, 61, 86)'
 assert t.locator('.ant-progress-circle-path').first.evaluate('el=>getComputedStyle(el).stroke')=='rgb(123, 178, 255)'
 t.evaluate('app.status.cpu.current=95')
 t.wait_for_timeout(620)
 assert t.locator('.ant-progress-circle-path').first.evaluate('el=>getComputedStyle(el).stroke')=='rgb(245, 108, 108)'
 print('GAUGE',t.locator('.resource svg path').evaluate_all('els => els.map(e=>[e.getAttribute("class"),e.getAttribute("stroke"),getComputedStyle(e).stroke])'))
 t.locator('.engine-version button').last.click()
 t.wait_for_timeout(390)
 assert t.locator('.ant-modal').first.is_visible()
 t.keyboard.press('Escape')
 def openpage(name,w,skin,shot=None):
  t.set_viewport_size({"width":w,"height":850})
  t.goto("http://panel.local/demo"+next(k for k,v in pages.items() if v==name))
  t.wait_for_timeout(450)
  pick(t,skin)
  t.wait_for_timeout(200)
  if shot:snap(t,shot)
  assert t.evaluate('document.documentElement.scrollWidth<=innerWidth'),(name,w)
 openpage('index',390,'violet','phone')
 t.locator('.drawer-handle').first.click()
 t.wait_for_timeout(400)
 assert t.locator('.ant-drawer-open').count()
 t.locator('.ant-drawer-open .ant-menu-item').nth(1).click()
 t.wait_for_timeout(650)
 print('DRAWER',t.url,errors)
 assert t.url.endswith('/inbounds')
 snap(t,'smalltable')
 assert t.locator('.ant-table-body').first.evaluate("el=>el.scrollWidth>el.clientWidth")
 openpage('vpn',1366,'green','vpn')
 openpage('setting',1366,'dark','settings')
 t.locator('.ant-tabs-tab').nth(2).click()
 t.wait_for_timeout(350)
 assert t.locator('textarea').first.is_visible()
 openpage('inbounds',1440,'blue','table')
 assert t.locator('.protocol').count()==8
 t.locator('.inbound-table .ant-btn-primary').first.click()
 t.wait_for_timeout(440)
 snap(t,'modal')
 assert t.locator('.ant-modal').first.is_visible()
 t.keyboard.press('Escape')
 openpage('inbounds',375,'dark')
 t.locator('.inbound-table .ant-btn-primary').first.click()
 t.wait_for_timeout(450)
 snap(t,'smallmodal')
 t.locator('.ant-modal-footer .ant-btn-primary').first.scroll_into_view_if_needed()
 assert t.locator('.ant-modal-footer .ant-btn-primary').first.is_visible()
 t.keyboard.press('Escape')
 t.wait_for_timeout(400)
 t.locator('.ant-table-row td:first-child a').nth(1).click()
 t.locator('.ant-dropdown-menu-item').filter(has_text='编辑').first.click()
 t.wait_for_timeout(450)
 snap(t,'l2tp')
 assert t.locator('.ant-modal .ant-alert-message').first.evaluate('el=>getComputedStyle(el).color')=='rgb(242, 246, 255)'
 assert t.locator('.ant-modal-title').filter(has_text='修改入站').first.is_visible()
 print('FORM',t.locator('.ant-modal-body').first.evaluate('el=>[el.scrollWidth,el.clientWidth]'))
 t.keyboard.press('Escape')
 for w in [360,768,1024,1440]:
  for name,skin in zip(['index','login','inbounds','vpn','setting'],['blue','dark','orange','silver','violet']):
   openpage(name,w,skin)
   print('WIDTH',w,name,t.evaluate('[document.documentElement.scrollWidth,document.querySelector(".drawer-handle")?.offsetWidth, document.getElementById("sider")?.offsetWidth]'))
 for pref in ['blue','violet','green','silver','orange','dark']:
  pick(t,pref)
  assert t.evaluate('document.documentElement.dataset.skin')==pref
 assert all(url in data for url in posts), posts
 print('CHECKS',errors)
 assert not errors
 b.close()
