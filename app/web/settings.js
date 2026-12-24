// 设置页：通知渠道、心跳、Home Assistant、只读令牌。
(function(){
var M=window.mc,h=M.h,type='ntfy',data=null;
function $(s){return document.querySelector(s)}
var F={ntfy:'<label>'+T('主题')+'<input type="text" name="topic" required placeholder="'+T('自己起一个别人猜不到的名字')+'"></label><label>'+T('服务器')+'<input type="url" name="url" placeholder="https://ntfy.sh"></label><label>'+T('令牌（可不填）')+'<input type="password" name="token" autocomplete="off"></label>',
telegram:'<label>'+T('机器人令牌')+'<input type="password" name="token" required autocomplete="off"></label><label>'+T('会话 ID')+'<input type="text" name="chat" required></label>',
webhook:'<label>'+T('地址')+'<input type="url" name="url" required placeholder="https://"></label><label>'+T('令牌（可不填）')+'<input type="password" name="token" autocomplete="off"></label>'};
var NAME={ntfy:'ntfy',telegram:'Telegram',webhook:'Webhook',feishu:T('飞书')};
function drawForm(){[].forEach.call($('#sttype').children,function(b){var on=b.dataset.t0===type;b.classList.toggle('on',on);b.setAttribute('aria-pressed',on)});$('#stadd').innerHTML=F[type]+'<button class="p">'+T('发测试并保存')+'</button>'}
$('#sttype').onclick=function(e){var b=e.target.closest('[data-t0]');if(b){type=b.dataset.t0;drawForm()}};
// 提交一个表单：按钮变忙，结果用提示条说
function send(path,body,btn,ok){var was=btn&&btn.textContent;if(btn){btn.disabled=true;btn.textContent=T('请稍候…')}
return fetch(path,{method:'POST',body:body,credentials:'same-origin'}).then(function(r){if(!r.ok)throw new Error('HTTP '+r.status);return r.json()}).then(function(j){if(!j.ok)throw new Error(j.msg);M.note(ok,'ok');return load().then(function(){return true})}).catch(function(e){M.note(e.message,'bad');return false}).then(function(y){if(btn&&btn.isConnected){btn.disabled=false;btn.textContent=was}return y})}
function form(f,o){var d=new URLSearchParams(new FormData(f));Object.keys(o||{}).forEach(function(k){d.set(k,o[k])});return d}
$('#stadd').onsubmit=function(e){e.preventDefault();var f=this;send('/settings/channel',form(f,{type:type}),$('#stadd button'),T('测试已发出，渠道已保存')).then(function(y){if(y)drawForm()})};
$('#stchans').onclick=function(e){var b=e.target.closest('button');if(!b)return;var key=b.dataset.key;if(b.dataset.do==='test')return void send('/settings/channel/test',new URLSearchParams({key:key}),b,T('测试已发出'));
M.ask(T('删除这个通知渠道？'),T('还没发出的通知不会再发到这里。'),T('删除'),true).then(function(y){if(y)send('/settings/channel/delete',new URLSearchParams({key:key}),null,T('已删除'))})};
$('#sthb').onsubmit=function(e){e.preventDefault();var u=this.url.value.trim();send('/settings/heartbeat',form(this),$('#sthb button'),u?T('心跳已开启'):T('心跳已关闭'))};
$('#stha').onsubmit=function(e){e.preventDefault();send('/settings/hass',form(this,{on:'1'}),this.go,T('已保存，正在连接')).then(function(){setTimeout(load,2500)})};
$('#haoff').onclick=function(){var f=$('#stha');M.ask(T('断开 Home Assistant？'),T('HA 里的这个设备和它的实体会一起移除。'),T('断开'),true).then(function(y){if(y)send('/settings/hass',form(f,{on:''}),null,T('已断开'))})};
$('#stpw').onsubmit=function(e){e.preventDefault();send('/settings/power',form(this),$('#stpw button'),this.price.value.trim()?T('电价已保存'):T('已清除电价'))};
$('#stpass').onsubmit=function(e){e.preventDefault();var f=this;if(f['new'].value!==f.again.value){M.note(T('两次输入的新密码不一样'),'bad');f.again.focus();return}
send('/settings/password',form(f),$('#stpass button'),T('密码已修改，其他浏览器要重新登录')).then(function(y){if(y)f.reset()})};
$('#sslist').onclick=function(e){var b=e.target.closest('[data-ss]');if(b)send('/settings/session/drop',new URLSearchParams({id:b.dataset.ss}),b,T('已退出'))};
$('#ssall').onclick=function(){M.ask(T('退出其他浏览器？'),T('它们要重新输入密码。'),T('全部退出'),true).then(function(y){if(y)send('/settings/session/drop',new URLSearchParams({others:'1'}),null,T('已退出'))})};
$('#rdtok').onclick=function(){var b=this;M.post('/settings/token',{}).then(function(j){M.copy(j.token,b)}).catch(function(e){M.note(T('取令牌失败：{0}',e.message),'bad')})};
$('#stlang').onclick=function(e){var b=e.target.closest('[data-lang]');if(!b||b.classList.contains('on'))return;fetch('/settings/lang',{method:'POST',body:new URLSearchParams({lang:b.dataset.lang}),credentials:'same-origin'}).then(function(r){return r.json()}).then(function(j){if(!j.ok)throw new Error(j.msg);location.reload()}).catch(function(e){M.note(e.message,'bad')})};
var TK={'ingest-token':[T('接入令牌'),T('上报脚本会自动读新的；写死在别处的要换掉。单独给设备发的令牌不受影响。')],'read-token':[T('只读令牌'),T('Prometheus 等读取方要换成新的。')],'push-token':[T('探针令牌'),T('给 /api/push 用，按文件读取的脚本会自动用新的。')],'agent-token':[T('AI 助手令牌'),T('按文件读取的助手会自动用新的，写死的要换掉。')]};
$('#sttok .tks').onclick=function(e){var b=e.target.closest('[data-tk]');if(b)M.ask(T('重置{0}？',TK[b.dataset.tk][0]),TK[b.dataset.tk][1],T('重置'),true).then(function(y){if(y)send('/settings/token/reset',new URLSearchParams({name:b.dataset.tk}),b,T('已重置'))})};
function pass(title,text,ok,more,go){var d=M.dialog(title,'<p class="mut">'+text+'</p>'+more+'<label>'+T('当前密码')+'<input type="password" name="password" autocomplete="current-password"></label>',ok,function(){var y=d.root.querySelector('.yes'),p=d.root.querySelector('[name=password]');if(y.disabled)return;if(!p.value)return p.focus();y.disabled=true;go(d,p.value).catch(function(e){M.note(e.message,'bad');y.disabled=false})})}
function answer(r){return r.json().then(function(j){if(!j.ok)throw new Error(j.msg);return j})}
$('#bkget').onclick=function(){pass(T('下载备份'),T('备份里有通知渠道的密钥和各种令牌，存在安全的地方。'),T('下载'),'',function(d,p){return fetch('/settings/backup',{method:'POST',body:new URLSearchParams({password:p}),credentials:'same-origin'}).then(function(r){if(!r.ok)throw new Error('HTTP '+r.status);if(/json/.test(r.headers.get('Content-Type')))return answer(r);var n=(/filename="([^"]+)/.exec(r.headers.get('Content-Disposition'))||[])[1];return r.blob().then(function(b){var a=document.createElement('a');a.href=URL.createObjectURL(b);a.download=n;a.click();setTimeout(function(){URL.revokeObjectURL(a.href)},9999);d.close();M.note(T('备份已下载'),'ok')})})})};
$('#bkput').onclick=function(){pass(T('从备份恢复'),T('现在的设置和历史会换成备份里的，登录密码不变。换下来的留在 data/before-restore。'),T('恢复'),'<label>'+T('备份文件')+'<input type="file" name="file" accept=".gz,application/gzip"></label>',function(d,p){var f=d.root.querySelector('[name=file]').files[0],b=new FormData();if(!f)return Promise.reject(new Error(T('先选备份文件')));b.append('password',p);b.append('file',f);
return fetch('/settings/restore',{method:'POST',body:b,credentials:'same-origin'}).then(answer).then(function(j){d.close();if(!j.restart)return void M.note(T('已准备好，重启控制台后生效'),'ok');M.note(T('正在重启控制台…'),'wait');
var n=0;(function again(){setTimeout(function(){fetch('/api/settings',{credentials:'same-origin'}).then(function(r){if(!r.ok)throw 0;M.flash(T('已从备份恢复'));location.reload()}).catch(function(){if(++n<30)again();else M.note(T('控制台还没起来，稍后刷新看看'),'bad')})},n?2000:4000)})()})})};
var first=true,ST={off:T('未连接'),connecting:T('连接中…'),ok:T('已连接'),error:T('连不上')};
function load(){return M.getJSON('/api/settings').then(function(j){data=j;
$('#stsub').textContent=j.pending?T('{0} 条通知等待发出',j.pending):j.channels.length?T('异常、恢复和整机问题会通知你'):T('还没有通知渠道，出问题时不会提醒你');
$('#stchans').innerHTML=j.channels.map(function(c){return '<div class="xrow still"><i class="dot ok"></i><b>'+NAME[c.type]+'</b><code>'+h(c.name)+'</code><span></span><button type="button" class="link" data-do="test" data-key="'+h(c.key)+'">'+T('发测试')+'</button>'+(c.lock?'':'<button type="button" class="link dgr" data-do="del" data-key="'+h(c.key)+'">'+T('删除')+'</button>')+'</div>'}).join('');
var ss=j.sessions||[];$('#ssall').hidden=ss.length<2;$('#sslist').innerHTML=ss.map(function(s){return '<div class="xrow still"><i class="dot '+(s.me?'ok':'idle')+'"></i><b>'+h(s.name||T('较早的登录'))+'</b><code>'+h(s.ip||'')+'</code><span>'+(s.me?T('这个浏览器'):s.seen?h(M.age(s.seen)):'')+'</span>'+(s.me?'':'<button type="button" class="link dgr" data-ss="'+h(s.id)+'">'+T('退出')+'</button>')+'</div>'}).join('');
$('#sttok .tks').innerHTML=j.tokens.map(function(k){return '<div class="xrow still"><i class="dot ok"></i><b>'+TK[k][0]+'</b><code>data/'+k+'</code><span></span><button type="button" class="link dgr" data-tk="'+k+'">'+T('重置')+'</button></div>'}).join('');$('#stver').textContent=j.version==='dev'?'':'mini-console '+j.version;
$('#hbst').textContent=j.heartbeat?T('已开启 · {0}',j.heartHost):T('未开启');
var a=j.hass,f=$('#stha');$('#hast').textContent=a.msg?T('{0}：{1}',ST[a.state],a.msg):ST[a.state];$('#hast').className=a.state==='error'?'bad':'';$('#haoff').hidden=!a.on;f.go.textContent=a.on?T('保存并重连'):T('连接');
$('#stlang').hidden=j.langs.length<2;if(first)$('#stlang .seg').innerHTML=j.langs.map(function(l){var on=l[0]===j.lang;return '<button type="button" lang="'+h(l[0])+'" data-lang="'+h(l[0])+'" class="'+(on?'on':'')+'" aria-pressed="'+on+'">'+h(l[1])+'</button>'}).join('');
$('#pwst').textContent=j.power.price?T('在「硬件」页显示'):T('未填');
if(first){first=false;var pw=$('#stpw');pw.unit.innerHTML=j.power.units.map(function(u){return '<option>'+h(u)+'</option>'}).join('');pw.unit.value=j.power.unit;pw.price.value=j.power.price||'';f.addr.value=a.addr||'';f.user.value=a.user||'';f.tls.checked=!!a.tls;f.pass.placeholder=a.hasPass?T('已保存，不改就留空'):'';
$('#harst').innerHTML=j.restartable.map(function(s){return '<label class="chk"><input type="checkbox" name="restart" value="'+h(s.id)+'"'+((a.restart||[]).indexOf(s.id)>=0?' checked':'')+'>'+h(s.name)+'</label>'}).join('')||'<span class="mut">'+T('没有可重启的服务')+'</span>'}
}).catch(function(e){M.note(T('读取失败：{0}',e.message),'bad')})}
drawForm();load();setInterval(function(){if(!document.hidden)load()},10000);
})();
