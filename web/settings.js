// 设置页：通知渠道、心跳、Home Assistant、只读令牌。
(function(){
var M=window.mc,h=M.h,type='ntfy',data=null;
function $(s){return document.querySelector(s)}
var F={ntfy:'<label>主题<input type="text" name="topic" required placeholder="自己起一个别人猜不到的名字"></label><label>服务器<input type="url" name="url" placeholder="https://ntfy.sh"></label><label>令牌（可不填）<input type="password" name="token" autocomplete="off"></label>',
telegram:'<label>机器人令牌<input type="password" name="token" required autocomplete="off"></label><label>会话 ID<input type="text" name="chat" required></label>',
webhook:'<label>地址<input type="url" name="url" required placeholder="https://"></label><label>令牌（可不填）<input type="password" name="token" autocomplete="off"></label>'};
var NAME={ntfy:'ntfy',telegram:'Telegram',webhook:'Webhook',feishu:'飞书'};
function drawForm(){[].forEach.call($('#sttype').children,function(b){var on=b.dataset.t0===type;b.classList.toggle('on',on);b.setAttribute('aria-pressed',on)});$('#stadd').innerHTML=F[type]+'<button class="p">发测试并保存</button>'}
$('#sttype').onclick=function(e){var b=e.target.closest('[data-t0]');if(b){type=b.dataset.t0;drawForm()}};
// 提交一个表单：按钮变忙，结果用提示条说
function send(path,body,btn,ok){var was=btn&&btn.textContent;if(btn){btn.disabled=true;btn.textContent='请稍候…'}
return fetch(path,{method:'POST',body:body,credentials:'same-origin'}).then(function(r){if(!r.ok)throw new Error('HTTP '+r.status);return r.json()}).then(function(j){if(!j.ok)throw new Error(j.msg);M.note(ok,'ok');return load().then(function(){return true})}).catch(function(e){M.note(e.message,'bad');return false}).then(function(y){if(btn&&btn.isConnected){btn.disabled=false;btn.textContent=was}return y})}
function form(f,o){var d=new URLSearchParams(new FormData(f));Object.keys(o||{}).forEach(function(k){d.set(k,o[k])});return d}
$('#stadd').onsubmit=function(e){e.preventDefault();var f=this;send('/settings/channel',form(f,{type:type}),$('#stadd button'),'测试已发出，渠道已保存').then(function(y){if(y)drawForm()})};
$('#stchans').onclick=function(e){var b=e.target.closest('button');if(!b)return;var key=b.dataset.key;if(b.dataset.do==='test')return void send('/settings/channel/test',new URLSearchParams({key:key}),b,'测试已发出');
M.ask('删除这个通知渠道？','还没发出的通知不会再发到这里。','删除',true).then(function(y){if(y)send('/settings/channel/delete',new URLSearchParams({key:key}),null,'已删除')})};
$('#sthb').onsubmit=function(e){e.preventDefault();var u=this.url.value.trim();send('/settings/heartbeat',form(this),$('#sthb button'),u?'心跳已开启':'心跳已关闭')};
$('#stha').onsubmit=function(e){e.preventDefault();send('/settings/hass',form(this,{on:'1'}),this.go,'已保存，正在连接').then(function(){setTimeout(load,2500)})};
$('#haoff').onclick=function(){var f=$('#stha');M.ask('断开 Home Assistant？','HA 里的这个设备和它的实体会一起移除。','断开',true).then(function(y){if(y)send('/settings/hass',form(f,{on:''}),null,'已断开')})};
$('#stpw').onsubmit=function(e){e.preventDefault();send('/settings/power',form(this),$('#stpw button'),this.price.value.trim()?'电价已保存':'已清除电价')};
$('#rdtok').onclick=function(){var b=this;M.post('/settings/token',{}).then(function(j){M.copy(j.token,b)}).catch(function(e){M.note('取令牌失败：'+e.message,'bad')})};
var first=true,ST={off:'未连接',connecting:'连接中…',ok:'已连接',error:'连不上'};
function load(){return M.getJSON('/api/settings').then(function(j){data=j;
$('#stsub').textContent=j.pending?j.pending+' 条通知等待发出':j.channels.length?'异常、恢复和整机问题会通知你':'还没有通知渠道，出问题时不会提醒你';
$('#stchans').innerHTML=j.channels.map(function(c){return '<div class="xrow still"><i class="dot ok"></i><b>'+NAME[c.type]+'</b><code>'+h(c.name)+'</code><span></span><button type="button" class="link" data-do="test" data-key="'+h(c.key)+'">发测试</button>'+(c.lock?'':'<button type="button" class="link dgr" data-do="del" data-key="'+h(c.key)+'">删除</button>')+'</div>'}).join('');
$('#hbst').textContent=j.heartbeat?'已开启 · '+j.heartHost:'未开启';
var a=j.hass,f=$('#stha');$('#hast').textContent=ST[a.state]+(a.msg?'：'+a.msg:'');$('#hast').className=a.state==='error'?'bad':'';$('#haoff').hidden=!a.on;f.go.textContent=a.on?'保存并重连':'连接';
$('#pwst').textContent=j.power.price?'在「硬件」页显示':'未填';
if(first){first=false;var pw=$('#stpw');pw.unit.innerHTML=j.power.units.map(function(u){return '<option>'+h(u)+'</option>'}).join('');pw.unit.value=j.power.unit;pw.price.value=j.power.price||'';f.addr.value=a.addr||'';f.user.value=a.user||'';f.tls.checked=!!a.tls;f.pass.placeholder=a.hasPass?'已保存，不改就留空':'';
$('#harst').innerHTML=j.restartable.map(function(s){return '<label class="chk"><input type="checkbox" name="restart" value="'+h(s.id)+'"'+((a.restart||[]).indexOf(s.id)>=0?' checked':'')+'>'+h(s.name)+'</label>'}).join('')||'<span class="mut">没有可重启的服务</span>'}
}).catch(function(e){M.note('读取失败：'+e.message,'bad')})}
drawForm();load();setInterval(function(){if(!document.hidden)load()},10000);
})();
