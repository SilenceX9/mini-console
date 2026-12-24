// 接入页：示例代码、令牌、已接入的服务。
(function(){
var M=window.mc,h=M.h,help='',kind=0;
function $(s){return document.querySelector(s)}
var S=M.site,TOK='TOKEN=$(cat '+S.token+')\n',LOCAL='http://127.0.0.1'+(location.port?':'+location.port:''),URL_=LOCAL+'/api/v1/';
var EX=[[T('在这台 Mac 上运行。原命令前加上这段前缀，就会自动上报成败、用时、CPU 和内存。'),S.report+' run backup --name '+T('每日备份')+' --every 86400 -- ./backup.sh'],
[T('在这台 Mac 上运行，每分钟一次。带上 pid，控制台会自动统计 CPU、GPU 和内存。'),TOK+"curl -m 5 "+URL_+"report -H \"Authorization: Bearer $TOKEN\" \\\n  -H 'Content-Type: application/json' -d '{\n    \"id\": \"queue\", \"name\": \""+T('转码队列')+"\", \"group\": \""+T('影视')+"\",\n    \"every\": 60, \"port\": 9000, \"pid\": '$$',\n    \"metrics\": [{\"name\": \""+T('排队')+"\", \"value\": 3, \"unit\": \""+T('个')+"\"}]\n  }'"],
[T('在这台 Mac 上运行一次，登记它的本机地址，之后由控制台定时检查。'),TOK+"curl -m 5 "+URL_+"report -H \"Authorization: Bearer $TOKEN\" \\\n  -H 'Content-Type: application/json' -d '{\n    \"id\": \"myweb\", \"name\": \""+T('我的网站')+"\", \"every\": 60, \"port\": 9000,\n    \"check\": {\"type\": \"http\", \"target\": \"http://127.0.0.1:9000/\"}\n  }'"],
[T('在这台 Mac 上运行，写入「最近发生」；带 notify=1 时同时发通知。服务要先接入过。'),TOK+"curl -m 5 "+URL_+"event -H \"Authorization: Bearer $TOKEN\" \\\n  -d id=backup -d title="+T('备份完成')+" -d message="+T('共12GB')+" -d notify=1"]];
function draw(){$('#cnote').textContent=EX[kind][0];$('#cnfar').hidden=kind!==1&&kind!==3;$('#cncode').textContent=EX[kind][1];mark('#cnkind','n',kind)}
function mark(box,key,v){[].forEach.call($(box).children,function(b){var on=b.dataset[key]===String(v);b.classList.toggle('on',on);b.setAttribute('aria-pressed',on)})}
$('#cnkind').onclick=function(e){var b=e.target.closest('[data-n]');if(b){kind=+b.dataset.n;draw()}};

/* ---------- 添加设备 ---------- */
var NETS=S.links.map(function(l){return [l.url,l.name,l.hint]});$('#cnbase').textContent=(NETS[0]||[location.origin])[0];if((!NETS.length||!/^(127\.|localhost|\[::1)/.test(location.hostname))&&!NETS.some(function(n){return n[0]===location.origin}))NETS.unshift([location.origin,T('当前地址'),T('和你现在打开的地址一样')]);
var OS={win:{name:T('台式机'),id:'pc',how:T('在那台电脑上按 Win 键，搜「PowerShell」并打开。以管理员身份打开的话，不登录也会上报。'),
cmd:function(u,t,id,n,a){n="'"+n.replace(/'/g,"''")+"'";return "$env:CONSOLE_URL='"+u+"'; $env:CONSOLE_TOKEN='"+t+"'; [Net.WebRequest]::DefaultWebProxy=$null; $f=\"$env:TEMP\\mini-device.ps1\"; iwr -UseBasicParsing -Headers @{Authorization=\"Bearer $env:CONSOLE_TOKEN\"} \"$env:CONSOLE_URL/api/v1/device.ps1\" -OutFile $f; powershell -ExecutionPolicy Bypass -File $f -Id "+id+' -Name '+n+(a?' -Alert':'')+' -Install'},
off:'powershell -ExecutionPolicy Bypass -File "$env:LOCALAPPDATA\\mini-device\\device.ps1" -Uninstall',tip:T('温度显示的是显卡的，Windows 读不到 CPU 温度。只有 N 卡能读到占用。')},
mac:{name:'MacBook',id:'mac',how:T('在那台 Mac 上打开「终端」。只支持 Apple 芯片。'),
cmd:function(u,t,id,n,a){return pre(u,t)+'mkdir -p ~/bin && curl -fsS --noproxy "*" -H "Authorization: Bearer $CONSOLE_TOKEN" $CONSOLE_URL/api/v1/device-mac -o ~/bin/mini-device.new && chmod +x ~/bin/mini-device.new && mv -f ~/bin/mini-device.new ~/bin/mini-device && ~/bin/mini-device device '+id+' --name '+sq(n)+(a?' --alert':'')+' install'},
off:'~/bin/mini-device device uninstall',tip:T('如果弹出「本地网络」权限，点允许。')},
linux:{name:'NAS',id:'nas',how:T('用 SSH 登录那台机器。不需要 root。'),
cmd:function(u,t,id,n,a){return pre(u,t)+'curl -fsS --noproxy "*" -H "Authorization: Bearer $CONSOLE_TOKEN" $CONSOLE_URL/api/v1/device.sh -o /tmp/mini-device && sh /tmp/mini-device '+id+' --name '+sq(n)+(a?' --alert':'')+' install'},
off:'sh ~/.mini-device/device.sh uninstall',tip:T('机器上要有 curl。')}};
function sq(s){return "'"+s.replace(/'/g,"'\\''")+"'"}
function pre(u,t){return 'export CONSOLE_URL='+u+' CONSOLE_TOKEN='+t+'; '}
var ua=navigator.userAgent,os=/Windows/.test(ua)?'win':/Linux|X11/.test(ua)&&!/Android/.test(ua)?'linux':/Mac/.test(ua)&&!/iPhone|iPad/.test(ua)?'mac':'win',net=0,exts=null,wait=null;
NETS.forEach(function(n,i){if(n[0]===location.origin)net=i});
$('#adnet').innerHTML=NETS.map(function(n,i){return '<button type="button" data-i="'+i+'">'+T(n[1])+'</button>'}).join('');
function taken(id){return !!M.svc(id)||(exts||[]).some(function(x){return x.id===id})}
// 名称 → 接入 ID。没改名称时自动避开已有的；填了已有设备的名称 = 重装那一台
function pick(){var typed=$('#adname').value.trim().replace(/["\r\n]/g,''),o=OS[os],same=typed&&(exts||[]).filter(function(x){return x.device&&x.name===typed})[0];if(same)return {id:same.id,name:typed,same:true};
var base=typed.toLowerCase().replace(/[^a-z0-9]+/g,'-').replace(/^-+|-+$/g,'').slice(0,30)||o.id,id=base,name=typed||o.name,n=1,names=(exts||[]).map(function(x){return x.name});
while(taken(id))id=base+'-'+(++n);if(!typed){var k=1,b=name;while(names.indexOf(name)>=0)name=b+' '+(++k)}return {id:id,name:name}}
function command(t){var p=pick();return OS[os].cmd(NETS[net][0],t,p.id,p.name,$('#adalert').checked)}
function drawAdd(){var o=OS[os],p=pick();mark('#ados','os',os);mark('#adnet','i',net);$('#adname').placeholder=p.name;$('#adhow').textContent=o.how;$('#adnote').textContent=T(NETS[net][2]);$('#adcode').textContent=command('••••••');
$('#adst').innerHTML=wait?wait.ok?'<b class="adok">✓ '+T('{0} 已连上',h(wait.name))+'</b> <a href="/s/'+h(wait.id)+'">'+T('打开它的页面')+'</a>':'<i class="adspin"></i>'+T('正在等 {0} 连上…',h(wait.name)):p.same?'<span class="adwarn">'+T('「{0}」已经接入过。只有重装同一台时才用这个名称，否则两台会混在一起。',h(p.name))+'</span>':T('运行后这里会显示「已连上」。');
$('#adhelp').innerHTML=[NETS[net][1]==='Tailscale'?T('那台设备要装 Tailscale，并登录同一个账号。'):T('先在那台设备的浏览器打开 {0}，打不开就换另一种连接方式。',NETS[net][0]),o.tip,T('改告警开关：填原来的名称，重新复制运行一次。改名称：先停用并移除，再重新添加。')].map(function(x){return '<li>'+h(x)+'</li>'}).join('')+'<li>'+T('停用：在那台设备上运行 {0}，再到下面「已接入」里移除。','<code>'+h(o.off)+'</code>')+'</li>'}
$('#ados').onclick=function(e){var b=e.target.closest('[data-os]');if(b){os=b.dataset.os;wait=null;drawAdd()}};
$('#adnet').onclick=function(e){var b=e.target.closest('[data-i]');if(b){net=+b.dataset.i;drawAdd()}};
$('#adname').oninput=function(){var v=this.value.replace(/["“”]/g,'');if(v!==this.value)this.value=v;wait=null;drawAdd()};$('#adalert').onchange=drawAdd;
$('#adcopy').onclick=function(){var b=this,p=pick();M.post('/ext/token',{device:p.id}).then(function(j){M.copy(command(j.token),b);var x=(exts||[]).filter(function(x){return x.id===p.id})[0];wait={id:p.id,name:p.name,last:x?x.last:0,at:Date.now()};drawAdd()}).catch(function(e){M.note(T('取令牌失败：{0}',e.message),'bad')})};
// 等设备连上：两秒看一次，10 分钟没动静就不再等
setInterval(function(){if(!wait||wait.ok||document.hidden)return;if(Date.now()-wait.at>600000){wait=null;drawAdd()}else load()},2000);
function seen(){if(!wait||wait.ok)return;var x=exts.filter(function(x){return x.id===wait.id})[0];if(x&&x.last>wait.last){wait.ok=true;M.poll()}}

$('#cncopy').onclick=function(){M.copy(EX[kind][1],this)};
$('#cptoken').onclick=function(){var b=this;M.post('/ext/token',{}).then(function(j){M.copy(j.token,b)}).catch(function(e){M.note(T('取令牌失败：{0}',e.message),'bad')})};
$('#cpai').onclick=function(){if(help)M.copy(T('把我的服务接入 mini-console 控制台，接口说明如下。先看服务是定时任务还是常驻服务，选最简单的接法；再按它的具体功能，挑我最关心的几项用 metrics、progress、took、actions 组成它的页面。上报失败不能影响服务本身。')+'\n\n'+help,this)};
var ST={off:T('离线'),ok:T('正常'),warn:T('不稳定'),bad:T('异常')};
function load(){M.getJSON('/api/ext').then(function(j){help=j.help;exts=j.services;seen();drawAdd();$('#cnhelp').textContent=help;$('#cncount').textContent=j.services.length?T('{0} 个',j.services.length):'';
$('#cnlist').innerHTML=j.services.map(function(x){var s=M.svc(x.id),off=s&&s.off,st=off?'off':s?s.status:x.status;return '<div class="xrow" data-go="/s/'+h(x.id)+'" tabindex="0" role="button"><i class="dot '+h(off?'sleep':st)+'"></i><b>'+h(x.name)+'</b><code>'+h(x.id)+'</code><span>'+(x.check?T('控制台每 {0}查一次',M.dur(Math.max(x.every,15))):T('上次上报 {0}',M.when(x.last))+(x.every?' · '+T('约每 {0}一次',M.dur(x.every)):''))+'</span><em>'+(ST[st]||T('检测中'))+'</em><button type="button" class="link dgr" data-unlink="'+h(x.id)+'">'+T('移除')+'</button></div>'}).join('')||'<p class="mut none">'+T('还没有接入任何设备或服务')+'</p>'}).catch(function(e){$('#cnlist').innerHTML='<p class="mut">'+T('读取失败：{0}',h(e.message))+'</p>'})}
window.cnReload=load;draw();drawAdd();load();setInterval(function(){if(!document.hidden)load()},5000);
})();
