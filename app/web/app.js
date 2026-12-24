(function(){
function $(s,r){return (r||document).querySelector(s)}
function $$(s,r){return [].slice.call((r||document).querySelectorAll(s))}
function h(s){return String(s==null?'':s).replace(/[&<>"']/g,function(c){return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]})}
function ic(n){return '<svg class="ic"><use href="#i-'+n+'"/></svg>'}
function el(html){var d=document.createElement('div');d.innerHTML=html;return d.firstElementChild}
function pad(n){return (n<10?'0':'')+n}
function hm(t){var d=new Date(t*1000);return pad(d.getHours())+':'+pad(d.getMinutes())}
function hms(t){var d=new Date(t*1000);return hm(t)+':'+pad(d.getSeconds())}
function md(t){var d=new Date(t*1000);return pad(d.getMonth()+1)+'-'+pad(d.getDate())}
function when(t){var d=new Date(t*1000),n=new Date(),y=new Date(n.getFullYear(),n.getMonth(),n.getDate()-1);
if(d.toDateString()===n.toDateString())return hm(t);if(d.toDateString()===y.toDateString())return T('昨天 {0}',hm(t));return md(t)+' '+hm(t)}
function dur(s){if(s<60)return T('{0} 秒',Math.max(s,1));if(s<3600)return T('{0} 分钟',Math.round(s/60));if(s<86400)return T('{0} 小时',+(s/3600).toFixed(1));return T('{0} 天',+(s/86400).toFixed(1))}
function mb(n){return n>=1024?(n/1024).toFixed(1)+' GB':n+' MB'}
function getJSON(u,o){return fetch(u,Object.assign({credentials:'same-origin'},o)).then(function(r){if(r.status===401)location.href='/login?next='+encodeURIComponent(location.pathname+location.search);if(!r.ok)throw new Error('HTTP '+r.status);return r.json()})}
function post(u,data){return getJSON(u,{method:'POST',body:new URLSearchParams(data)})}
// 选了哪个视图、设备、时间范围也写进网址，刷新、收藏、发给别人都是同一个画面；网址里没写的用上次的选择
function urlGet(k,ok){var v=new URLSearchParams(location.search).get(k);return v&&ok.test(v)?v:null}
function urlSet(k,v){var u=new URLSearchParams(location.search);if(v)u.set(k,v);else u.delete(k);var q=u.toString();history.replaceState(null,'',location.pathname+(q?'?'+q:'')+location.hash)}
function store(k,v){try{if(v===undefined)return localStorage.getItem(k);localStorage.setItem(k,v)}catch(e){return null}}

var boot=$('#boot'),isHome=!!boot,state=boot?JSON.parse(boot.textContent):null,stale=false;
var STATUS={ok:T('正常'),warn:T('不稳定'),bad:T('异常'),unk:T('检测中'),sleep:T('休眠中')},RANK={bad:0,warn:1,unk:2,ok:3},GROUP_MAX=10;
// 列表里单独占一行的：并进别人页面的，出问题才单列
function listed(a){return a.filter(function(s){return !s.fam||s.status==='bad'||s.status==='warn'})}
function count(a,st){return a.filter(function(s){return s.status===st}).length}
function byRank(a){return a.map(function(s,i){return [s,i]}).sort(function(x,y){return RANK[x[0].status]-RANK[y[0].status]||x[1]-y[1]}).map(function(x){return x[0]})}
function inGroup(g){return state.svcs.filter(function(s){return s.group===g})}
// 显示用的状态：正常但在休眠的单独叫「休眠中」，计数和筛选仍按正常算
function look(s){return s.sleep&&s.status==='ok'?'sleep':s.status}
function label(s){return s.word&&s.status==='ok'?s.word:s.off&&s.status==='ok'?T('离线'):STATUS[look(s)]}
function svc(id){return state&&state.svcs.filter(function(s){return s.id===id})[0]}
function byLabel(l){return state&&state.svcs.filter(function(s){return s.label===l})[0]}
function recentFails(s){return s.bars.filter(function(b){return b.c==='r'}).length}

/* ---------- 提示和确认框 ---------- */
var toasts=el('<div class="toasts" aria-live="polite"></div>');document.body.appendChild(toasts);
function note(text,kind,action){var n=el('<div class="note '+(kind||'')+'"><span></span></div>');n.firstChild.textContent=text;
if(action){var b=el('<button type="button"></button>');b.textContent=action.label;b.onclick=function(){n.remove();action.run()};n.appendChild(b)}
if(kind!=='wait'){var x=el('<button type="button" class="link" aria-label="'+T('关闭')+'">'+ic('x')+'</button>');x.onclick=function(){n.remove()};n.appendChild(x);if(!action)setTimeout(function(){n.remove()},kind==='bad'?20000:8000);else if(kind!=='bad')setTimeout(function(){n.remove()},8000)}
toasts.appendChild(n);return n}
var modal=null;
function ask(title,body,ok,danger){return new Promise(function(done){var last=document.activeElement;
modal=el('<div class="shade"><div class="modal" role="alertdialog" aria-modal="true"><h4></h4><p></p><div class="acts"><button type="button" class="no">'+T('取消')+'</button><button type="button" class="yes '+(danger?'danger':'p')+'"></button></div></div></div>');
$('h4',modal).textContent=title;$('p',modal).textContent=body||'';$('.yes',modal).textContent=ok;
function end(v){modal.remove();modal=null;if(last&&last.focus)last.focus();done(v)}
modal.onclick=function(e){if(e.target===modal||e.target.closest('.no'))end(false);else if(e.target.closest('.yes'))end(true)};modal.close=function(){end(false)};
document.body.appendChild(modal);$('.no',modal).focus()})}
function copyText(s,b){var o=b.innerHTML,done=function(){b.textContent=T('已复制');setTimeout(function(){b.innerHTML=o},1200)};
if(navigator.clipboard&&window.isSecureContext){navigator.clipboard.writeText(s).then(done)}else{var t=document.createElement('textarea');t.value=s;t.readOnly=true;t.style.position='fixed';t.style.opacity=0;document.body.appendChild(t);t.select();t.setSelectionRange(0,s.length);if(document.execCommand('copy'))done();else note(T('复制失败，请手动选中复制'),'bad');t.remove()}}
window.consoleCopy=copyText;
// 带表单的弹窗；点「确定」不自动关，由调用方决定
function dialog(title,html,ok,submit,cls){if(modal)modal.close();var last=document.activeElement,d={};
var root=el('<div class="shade"><div class="modal form '+(cls||'')+'" role="dialog" aria-modal="true"><h4></h4><div class="mbody"></div><div class="acts"><button type="button" class="no">'+T('取消')+'</button><button type="button" class="yes p"></button></div></div></div>');
$('h4',root).textContent=title;$('.mbody',root).innerHTML=html;$('.yes',root).textContent=ok;
d.root=root;d.close=function(){if(!root.isConnected)return;if(d.onclose)d.onclose();root.remove();if(modal===root)modal=null;if(last&&last.isConnected&&last.focus)last.focus()};
root.close=d.close;root.onclick=function(e){if(e.target.closest('.no'))d.close();else if(e.target.closest('.yes'))submit()};
root.addEventListener('keydown',function(e){if(e.key==='Enter'&&e.target.tagName==='INPUT'&&!e.isComposing){e.preventDefault();$('.yes',root).click()}});
modal=root;document.body.appendChild(root);var f=$('input',root)||$('.no',root);f.focus();return d}
// 摄像头画面：mode 为 cached（只拿缓存）/ fresh / 空
function camShot(id,mode){return fetch('/cams/snap?src='+encodeURIComponent(id)+(mode?'&'+mode+'=1':''),{credentials:'same-origin'}).then(function(r){if(r.status===204)return null;if(!r.ok)throw new Error('HTTP '+r.status);var at=+r.headers.get('X-Shot-Unix');return r.blob().then(function(b){return {url:URL.createObjectURL(b),at:at}})})}
function age(at){if(!at)return '';var s=Date.now()/1000-at;return s<90?T('刚刚'):s<3600?T('{0} 分钟前',Math.round(s/60)):when(at)}
// 页面要重新加载时，把提示带过去
function flash(t){try{sessionStorage.setItem('flash',t)}catch(e){}}
try{var fl=sessionStorage.getItem('flash');if(fl){sessionStorage.removeItem('flash');note(fl,'ok')}}catch(e){}
var priv=window.mcPriv||{};
var SITE={name:'',short:'',links:[]};try{SITE=JSON.parse(document.body.dataset.site)}catch(e){}
window.mc={site:SITE,urlGet:urlGet,urlSet:urlSet,acts:acts,look:function(s){var k=look(s);return [k,label(s)]},mval:mval,mspark:mspark,heat:heat,eventHTML:eventHTML,mute:mute,unlink:unlink,svc:svc,openSvc:openSvc,when:when,dur:dur,mb:mb,hm:hm,hms:hms,md:md,isHome:isHome,setStale:function(v){if(stale!==v){stale=v;redraw()}},ask:ask,note:note,post:post,getJSON:getJSON,h:h,el:el,store:store,dialog:dialog,shot:camShot,age:age,flash:flash,copy:copyText,ic:ic,restartBusy:function(l){return !!busy[l]},state:function(){return state},stale:function(){return stale},poll:function(){glancePoll()},home:function(){if(isHome)drawHome()},past:function(m){pastM=m;drawHome()},day:function(d){dayD=d;if(isHome&&state)drawHome()}};
function glancePoll(){poll(true)}

/* ---------- 重启和立即检查 ---------- */
var busy={},checking={};
function restart(label,name,extra){if(busy[label])return;var s=byLabel(label);
if(!extra)extra=priv.restartNote&&priv.restartNote(label);
ask(T('重启 {0}？',name),extra||(s&&s.status==='bad'?T('这个服务现在异常，重启试试能否恢复。'):T('服务会中断几秒。')),T('重启'),true).then(function(yes){if(!yes||busy[label])return;busy[label]=true;redraw();
var w=note(T('正在重启 {0}…',name),'wait');setTimeout(function(){w.classList.add('beam')},3000); // 超过 3 秒才加流光
post('/restart',{label:label}).then(function(j){w.remove();
var log={label:T('查看日志'),run:function(){openLog(label,name)}};
if(j.state==='recovered')note(T('{0} 已恢复正常（{1} 秒）',name,j.sec),'ok');
else if(j.state==='pending')note(T('{0} 已重启，几分钟内的下次检查会确认状态',name),'',log);
else if(j.state==='failed')note(T('{0} 已重启，{1} 秒后仍异常：{2}',name,j.sec,j.msg),'bad',log);
else note(T('重启 {0} 失败：{1}',name,j.msg),'bad',log)})
.catch(function(e){w.remove();note(T('重启结果未知（{0}），请看状态和日志确认',e.message),'bad')})
.finally(function(){delete busy[label];redraw();poll()})})}
function checkNow(id){var s=svc(id);if(!s||checking[id])return;checking[id]=true;redraw();
post('/check',{id:id}).then(function(j){
if(j.state==='ok')note(j.ms?T('{0} 检查通过（{1} ms）',s.name,j.ms):T('{0} 检查通过',s.name),'ok');
else if(j.state==='bad')note(T('{0} 检查未通过：{1}',s.name,j.msg),'bad');
else note(T('{0} 由探针上报，请等下次更新',s.name),'')})
.catch(function(e){note(T('检查请求出错：{0}',e.message),'bad')})
.finally(function(){delete checking[id];poll(true);redraw()})}

var acting={};
function runAct(id,act){var s=svc(id),x=s&&(s.actions||[]).filter(function(a){return a.id===act})[0],k=id+'/'+act;if(!x||acting[k])return;
(x.confirm?ask(T('{0}？',x.name),T('会通知 {0} 执行。',s.name),x.name):Promise.resolve(true)).then(function(y){if(!y)return;acting[k]=true;redraw();
post('/ext/action',{id:id,action:act}).then(function(j){note(s.name+' · '+(j.ok?T('{0}：{1}',x.name,j.msg||T('已执行')):T('{0}失败：{1}',x.name,j.msg||T('没有说明原因'))),j.ok?'ok':'bad')}).catch(function(e){note(T('{0}：结果未知（{1}）',x.name,e.message),'bad')}).finally(function(){delete acting[k];redraw();poll(true)})})}
// 静音：选时长；已静音就直接恢复
function mute(id,name,until,after){function put(n){post('/mute',{id:id,hours:n}).then(function(){note(n?T('{0} 的告警已静音',name):T('{0} 的告警已恢复',name),'ok');poll(true);if(after)after()}).catch(function(e){note(T('设置失败：{0}',e.message),'bad')})}
if(until)return put(0);
var d=dialog(T('静音 {0} 的告警',name),'<p>'+T('只是不发通知，状态照常记录。')+'</p><div class="picks"><button type="button" data-h="1">'+T('{0} 小时',1)+'</button><button type="button" data-h="8">'+T('{0} 小时',8)+'</button><button type="button" data-h="24">'+T('{0} 天',1)+'</button><button type="button" data-h="168">'+T('{0} 天',7)+'</button></div>','',null,'nook');
$('.picks',d.root).onclick=function(e){var b=e.target.closest('[data-h]');if(b){d.close();put(+b.dataset.h)}}}
function unlink(id,after){var s=svc(id),n=s?s.name:id;ask(T('移除 {0}？',n),T('历史记录会一起删除。没停用的服务下次上报时可能重新出现。'),T('确认移除'),true).then(function(y){if(!y)return;post('/ext/delete',{id:id}).then(function(){closeDrawer();note(T('{0} 已移除',n),'ok');poll(true);if(after)after()}).catch(function(e){note(T('移除失败：{0}',e.message),'bad')})})}

/* ---------- 抽屉：服务详情、日志 ---------- */
var dr=null;
function closeDrawer(){if(!dr)return;clearInterval(dr.timer);dr.root.remove();var last=dr.last;dr=null;if(location.hash)history.replaceState(null,'',location.pathname+location.search);markSel();if(last&&last.isConnected&&last.focus)last.focus({preventScroll:true})}
function shell(kind){var last=dr?dr.last:document.activeElement;if(dr){clearInterval(dr.timer);dr.root.remove()}
var root=el('<div class="dd-shade"><div class="drawer" role="dialog" aria-modal="true"><div class="dr-hd"></div><div class="dr-tabs" hidden></div><div class="dr-body"></div><div class="dr-ft"></div></div></div>');
dr={kind:kind,root:root,box:root.firstElementChild,last:last,hd:$('.dr-hd',root),tabs:$('.dr-tabs',root),body:$('.dr-body',root),ft:$('.dr-ft',root)};
root.addEventListener('mousedown',function(e){if(e.target===root)root.down=true});
root.addEventListener('click',function(e){if(e.target===root&&root.down){e.stopPropagation();closeDrawer()}root.down=false});
document.body.appendChild(root);return dr}
function closeBtn(){return '<button type="button" class="x" data-close aria-label="'+T('关闭')+'">'+ic('x')+'</button>'}
function openSvc(id,tab){if(!state)return;var s=svc(id);if(!s)return;var d=shell('svc');d.id=id;d.tab=tab&&s.label?tab:'info';d.data=null;
history.replaceState(null,'',location.pathname+location.search+'#s='+id);
drawHead();showTab(d.tab);markSel();d.box.tabIndex=-1;d.box.focus({preventScroll:true})}
function openLog(label,name){withState(function(){var s=byLabel(label);if(s)openSvc(s.id,'log');else note(T('清单里没有{0}',name||T('这个服务')),'bad')})}
function withState(fn){if(state)return fn();getJSON('/api/state').then(function(j){state=j;redraw();fn()}).catch(function(e){note(T('读取状态失败：{0}',e.message),'bad')})}
function drawHead(){var d=dr,s=svc(d.id);if(!s)return;
var head='<img src="'+h(s.img)+'" alt=""><div class="t"><b>'+h(s.name)+'</b><small>'+h(T(s.group))+(s.detail&&s.status!=='bad'?' · '+h(s.detail):'')+'</small></div><span class="pill '+look(s)+'">'+label(s)+'</span>'+closeBtn();if(d.hdHTML!==head){d.hdHTML=head;d.hd.innerHTML=head}
var tabs='<button type="button" data-tab="info" class="'+(d.tab==='info'?'on':'')+'">'+T('概况')+'</button><button type="button" data-tab="log" class="'+(d.tab==='log'?'on':'')+'">'+T('日志')+'</button>';d.tabs.hidden=!s.label;if(d.tabsHTML!==tabs){d.tabsHTML=tabs;d.tabs.innerHTML=tabs}
var a=acts(s,false);
if(d.ftHTML!==a){d.ftHTML=a;d.ft.innerHTML=a}}
// 抽屉底部和通用页面右上角的按钮
function acts(s,page){var a='';if(s.link&&!(page&&s.link===s.home))a+='<a class="btn p" href="'+h(s.link)+'"'+(s.page?'':' target="_blank" rel="noopener"')+'>'+ic('ext')+(s.page?T('进入'):T('打开'))+'</a>';
if(s.home.indexOf('/q/')===0)a+='<a class="btn" href="'+h(s.home)+'">'+ic('search')+T('查询')+'</a>';
if(!page&&s.home.indexOf('/s/')===0)a+='<a class="btn'+(s.link?'':' p')+'" href="'+h(s.home)+'">'+ic('layout')+T('打开完整页面')+'</a>';
if(page&&s.label)a+='<button type="button" data-log="'+h(s.label)+'" data-name="'+h(s.name)+'">'+ic('log')+T('日志')+'</button>';
if(s.probe)a+='<button type="button" data-check="'+h(s.id)+'"'+(checking[s.id]?' disabled':'')+'>'+ic('refresh')+(checking[s.id]?T('检查中…'):T('立即检查'))+'</button>';
if(s.restart)a+='<button type="button" class="d" data-restart="'+h(s.label)+'" data-name="'+h(s.name)+'"'+(busy[s.label]?' disabled':'')+'>'+ic('restart')+(busy[s.label]?T('重启中…'):T('重启'))+'</button>';
(s.actions||[]).forEach(function(x){a+='<button type="button" data-act="'+h(x.id)+'" data-svc="'+h(s.id)+'"'+(acting[s.id+'/'+x.id]?' disabled':'')+'>'+h(acting[s.id+'/'+x.id]?T('执行中…'):x.name)+'</button>'});
a+=(page?'':'<span class="sp"></span>')+'<button type="button" class="link" data-mute="'+h(s.id)+'">'+(s.muted?T('恢复告警'):T('静音告警'))+'</button>';if(s.ext)a+='<button type="button" class="link dgr" data-unlink="'+h(s.id)+'">'+T('移除')+'</button>';
return a}
function showTab(t){var d=dr;d.tab=t;clearInterval(d.timer);d.box.classList.toggle('wide',t==='log');d.body.className='dr-body'+(t==='log'?' log':'');d.body.innerHTML='';drawHead();if(t==='log')logTab(d);else{drawInfo();loadInfo()}}
function loadInfo(){var d=dr;if(!d||d.kind!=='svc'||d.tab!=='info')return;getJSON('/api/detail?id='+encodeURIComponent(d.id)).then(function(j){if(dr!==d||d.tab!=='info')return;d.data=j;drawInfo()}).catch(function(e){if(dr===d&&!d.data){d.err=e.message;drawInfo()}})}
function level(c){if(!c.n)return '';if(c.ok===c.n)return 'ok';var r=c.ok/c.n;return r>=.95?'minor':r>=.8?'warn':'bad'}
function heat(hours){var rows=[],cur=null;hours.forEach(function(c){var d=md(c.t);if(!cur||cur.d!==d){cur={d:d,cells:[]};rows.push(cur)}cur.cells[new Date(c.t*1000).getHours()]=c});
rows=rows.filter(function(r){return r.cells.some(function(c){return c&&c.n})});
if(!rows.length)return '<div class="tip">'+T('暂无记录')+'</div>';
return '<div class="hm">'+rows.map(function(r){var out='<span>'+r.d+'</span>';for(var i=0;i<24;i++){var c=r.cells[i];out+='<i class="'+(c?level(c):'')+'" data-t="'+T('{0} {1} 时 · {2}',r.d,pad(i),c&&c.n?(c.n-c.ok?T('失败 {0} 次 / 共 {1} 次',c.n-c.ok,c.n):T('{0} 次全部正常',c.n)):T('暂无记录'))+'"></i>'}return '<div class="hm-row">'+out+'</div>'}).join('')+'</div><div class="hm-axis"><span>'+T('{0} 时',0)+'</span><span>6</span><span>12</span><span>18</span></div><div class="tip">'+T('一格一小时，指向或点格子看次数')+'</div>'}
function line(vals,max,cls){var n=vals.length;if(n<2)return '';return '<polyline class="'+(cls||'')+'" points="'+vals.map(function(v,i){return v<0?'':(i*300/(n-1)).toFixed(1)+','+(50-Math.min(v/max,1)*48).toFixed(1)}).join(' ')+'"/>'}
function mspark(v){var lo=Math.min.apply(null,v),hi=Math.max.apply(null,v);return '<svg class="spark s" viewBox="0 0 300 52" preserveAspectRatio="none">'+line(v.map(function(x){return hi>lo?(x-lo)/(hi-lo)*.9+.05:.5}),1)+'</svg>'}
function latency(lat){var pts=lat.filter(function(p){return p.ok&&p.ms>0});if(pts.length<2)return '';var ms=pts.map(function(p){return p.ms}),so=ms.slice().sort(function(a,b){return a-b}),max=so[so.length-1]||1,mid=so[so.length>>1],n=lat.length;
var marks=lat.map(function(p,i){return p.ok?'':'<line class="f" x1="'+(i*300/(n-1||1)).toFixed(1)+'" x2="'+(i*300/(n-1||1)).toFixed(1)+'" y1="38" y2="50"/>'}).join('');
return '<div class="viz"><div class="viz-hd"><span>'+T('延迟（最近 {0} 次检查）',n)+'</span><b class="num">'+T('最新 {0} · 中位 {1} · 最高 {2} ms',ms[ms.length-1],mid,max)+'</b></div><svg class="spark" viewBox="0 0 300 52" preserveAspectRatio="none">'+'<line x1="0" x2="300" y1="'+(50-mid/max*48).toFixed(1)+'" y2="'+(50-mid/max*48).toFixed(1)+'"/>'+line(lat.map(function(p){return p.ok&&p.ms>0?p.ms:-1}),max)+marks+'</svg></div>'}
function eventHTML(e,withName){var title=e.type==='note'?(withName?e.name+' · ':'')+(e.text||''):e.type==='down'?(withName?T('{0} 异常',e.name):T('异常')):e.type==='up'?(withName?T('{0} 恢复',e.name):T('恢复')):(withName?T('重启 {0}##记录',e.name):T('重启')),sub=e.type==='up'?T('中断 {0}',dur(e.dur||0)):(e.msg||'');
return '<i></i><time>'+when(e.t)+'</time><div><b>'+h(title)+'</b><small>'+h(sub)+'</small></div>'}
function drawInfo(){var d=dr;if(!d||d.kind!=='svc'||d.tab!=='info')return;var s=svc(d.id),j=d.data;if(!s)return;var top=d.body.scrollTop,tips=$$('.tip',d.body).map(function(t){return t.textContent});
var o='';if(s.status==='bad')o+='<div class="banner">'+(s.since?T('{0}（{1} 起，已 {2}）',h(s.detail),when(s.since),dur(state.now-s.since)):h(s.detail))+'</div>';
else if(s.sleep&&s.status==='ok')o+='<div class="banner sleep">'+h(s.sleep)+'</div>';else if(s.status==='warn'&&s.said)o+='<div class="banner warn">'+h(s.detail||T('服务上报为不稳定'))+'</div>';else if(s.status==='warn')o+='<div class="banner warn">'+T('当前正常，但最近 40 次检查失败了 {0} 次',recentFails(s))+'</div>';
if(s.muted)o+='<div class="banner sleep">'+T('告警已静音，到 {0}',when(s.muted))+'</div>';
if(s.metrics&&s.metrics.length)o+='<div class="metrics">'+s.metrics.map(function(m){return '<div><span>'+h(m.name)+'</span><b>'+mval(m)+'</b>'+(m.hist&&m.hist.length>2?mspark(m.hist):'')+'</div>'}).join('')+'</div>';
o+='<div class="stat"><div><span>'+T('24 小时可用率')+'</span><b>'+h(j?j.up24:'…')+'</b></div><div><span>'+T('7 天可用率')+'</span><b>'+h(j?j.up7:'…')+'</b></div><div><span>'+T('延迟')+'</span><b>'+h(s.lat||'—')+'</b></div><div><span>'+(j&&j.procs>1?T('内存（{0} 个进程）',j.procs):T('内存'))+'</span><b>'+h(s.mem||'—')+'</b></div></div>';
o+='<div class="viz"><div class="viz-hd"><span>'+T('最近 40 次检查')+'</span></div><div class="bars recent">'+s.bars.map(function(b){return '<u class="'+b.c+'" data-t="'+h(b.t)+'" title="'+h(b.t)+'"></u>'}).join('')+'</div><div class="tip">'+T('指向或点色条看时间和原因')+'</div></div>';
if(j){o+='<div class="viz"><div class="viz-hd"><span>'+T('近 7 天')+'</span></div>'+heat(j.hours)+'</div>'+latency(j.lat);
if(j.fails.length)o+='<div class="viz"><div class="viz-hd"><span>'+T('最近失败')+'</span></div><ul class="flist">'+j.fails.slice(0,8).map(function(f){return '<li><time>'+when(f.t)+'</time><span>'+h(f.err||T('失败'))+'</span></li>'}).join('')+'</ul></div>';
if(j.events.length)o+='<div class="viz"><div class="viz-hd"><span>'+T('异常和重启记录')+'</span></div><ul class="events">'+j.events.slice(0,8).map(function(e){return '<li class="'+h(e.type)+'">'+eventHTML(e)+'</li>'}).join('')+'</ul></div>';
o+='<div class="kv">'+T('检查方式：{0}',h(T(j.how)))+(j.last?(j.every?T('，上次 {0}，约每 {1}一次',when(j.last),dur(j.every)):T('，上次 {0}',when(j.last))):'')+(s.why?'<br>'+h(s.why):'')+(j.note?'<br>'+h(j.note):'')+'</div>'}
else if(d.err)o+='<div class="banner">'+T('读取详情失败：{0}',h(d.err))+'</div>';
if(o===d.infoHTML&&d.body.firstChild)return;d.infoHTML=o;d.body.innerHTML=o;
var fresh=!d.qr&&priv.drawer&&priv.drawer(s);if(fresh)d.qr=fresh.box;
if(d.qr){var bn=$('.banner',d.body);d.body.insertBefore(d.qr,bn?bn.nextSibling:d.body.firstChild);
if(fresh)fresh.start(function(){poll(true);loadInfo()})}
$$('.tip',d.body).forEach(function(t,i){if(tips[i]&&tips.length===$$('.tip',d.body).length)t.textContent=tips[i]});d.body.scrollTop=top}

var reErr=/error|fail|fatal|panic|traceback|exception|refused|失败|错误|异常/i,reWarn=/warn|timeout|警告|超时/i; // i18n:ok
function logTab(d){var s=svc(d.id);
d.body.innerHTML='<div class="tools"><div class="seg streams" hidden><button type="button" data-stream="out">'+T('输出')+'</button><button type="button" data-stream="err">'+T('错误输出')+'</button></div><input type="search" class="kw" placeholder="'+T('过滤关键词')+'" aria-label="'+T('过滤日志')+'"><label class="chk"><input type="checkbox" class="only">'+T('只看错误')+'</label></div><div class="tools"><button type="button" class="pause">'+T('暂停刷新')+'</button><button type="button" class="copy">'+ic('copy')+T('复制')+'</button><a class="btn" target="_blank" rel="noopener">'+ic('ext')+T('新窗口打开')+'</a><small></small></div><div class="logbox"><div>'+T('读取中…')+'</div></div>';
var box=$('.logbox',d.body),text=null,paused=false,loading=false,stream=s.status==='bad'?'err':'out',seq=0;
function url(base){return base+'?label='+encodeURIComponent(s.label)+'&stream='+stream}
function draw(force){if(text===null)return;var bottom=force||box.scrollHeight-box.scrollTop-box.clientHeight<40,only=$('.only',d.body).checked,kw=$('.kw',d.body).value.trim().toLowerCase();
var rows=text.split('\n').map(function(l){var c=reErr.test(l)?'err':reWarn.test(l)?'wrn':'';return (only&&c!=='err')||(kw&&l.toLowerCase().indexOf(kw)<0)?'':'<div class="'+c+'">'+(h(l)||'&nbsp;')+'</div>'}).join('');
box.innerHTML=rows||'<div>'+(only||kw?T('最近 300 行里没有匹配的内容'):T('日志是空的'))+'</div>';if(bottom)box.scrollTop=box.scrollHeight}
function load(force){if(!force&&(loading||document.hidden))return;loading=true;var my=++seq;getJSON(url('/api/log')).then(function(j){if(my!==seq)return;stream=j.stream;
var seg=$('.streams',d.body);seg.hidden=!j.hasErr;$$('button',seg).forEach(function(b){b.classList.toggle('on',b.dataset.stream===stream)});$('a.btn',d.body).href=url('/log');
if(j.text!==text||force){text=j.text;draw(force)}$('.tools small',d.body.children[1]).textContent=T('最近 300 行 · 更新于 {0}',hms(Date.now()/1000))})
.catch(function(e){if(my===seq)$('small',d.body.children[1]).textContent=T('读取失败：{0}',e.message)}).finally(function(){if(my===seq)loading=false})}
$('.only',d.body).onchange=function(){draw(true)};$('.kw',d.body).oninput=function(){draw(true)};
$('.streams',d.body).onclick=function(e){var b=e.target.closest('[data-stream]');if(b){stream=b.dataset.stream;text=null;box.innerHTML='<div>'+T('读取中…')+'</div>';load(true)}};
$('.pause',d.body).onclick=function(){paused=!paused;this.textContent=paused?T('继续刷新'):T('暂停刷新');if(!paused)load()};
$('.copy',d.body).onclick=function(){copyText($$('div',box).map(function(x){return x.textContent}).join('\n'),this)};
d.timer=setInterval(function(){if(!paused)load()},3000);load(true)}

function openRes(){location.href="/hw"}

/* ---------- 快捷搜索 ---------- */
var cmd=null;
function closeCmd(){if(cmd){cmd.remove();cmd=null}}
function commands(q){var list=[['概览','/','overview home'], // i18n:ok
['硬件','/hw','cpu gpu 内存 温度 功耗 进程 资源占用 高峰 hardware memory temperature power processes usage peaks'], // i18n:ok
['接入','/connect','api 接口 令牌 connect token'], // i18n:ok
['设置','/settings','通知 告警 飞书 ntfy telegram webhook home assistant prometheus 退出登录 settings notifications alerts feishu sign out log out']]; // i18n:ok
var pages=list.concat(svc('mlx')?[['本地模型','/mlx','local model']]:[],(state?state.svcs:[]).filter(function(s){return s.page&&s.id!=='mlx'&&!(priv.pages||[]).some(function(p){return p[1]===s.link})}).map(function(s){return [s.name,s.link]}),priv.pages||[]).map(function(p){return {t:T(p[0]),k:p[0]+' '+T(p[0])+' 页面 page '+(p[2]||''),s:T('页面'),run:function(){location.href=p[1]}}}); // i18n:ok
var svcs=[],acts=[];
byRank(state?state.svcs:[]).forEach(function(s){var base=s.name+' '+s.short+' '+s.group+' '+T(s.group)+' '+label(s);
svcs.push({t:s.name,k:base,s:label(s),dot:s.status,run:function(){openSvc(s.id)}});
if(s.label){acts.push({t:s.name+' · '+T('日志'),k:base+' 日志 log '+T('日志'),s:T('查看日志'),run:function(){openSvc(s.id,'log')}})} // i18n:ok
if(s.restart)acts.push({t:T('重启 {0}',s.name),k:base+' 重启 restart '+T('重启'),s:T('需要确认'),run:function(){restart(s.label,s.name)}})}); // i18n:ok
if(!q)return svcs.filter(function(c){return c.dot!=='ok'}).concat(pages,svcs.filter(function(c){return c.dot==='ok'}));
var words=q.toLowerCase().split(/\s+/);return svcs.concat(pages,acts).filter(function(c){var k=(c.k+' '+c.t).toLowerCase();return words.every(function(w){return k.indexOf(w)>=0})})}
function openCmd(){if(cmd||modal)return;withState(function(){if(cmd)return;var list=[],i=0;
cmd=el('<div class="cmd-shade"><div class="cmdk" role="dialog" aria-modal="true" aria-label="'+T('快捷搜索')+'"><input type="text" placeholder="'+T('搜索服务、页面，或输入“日志”“重启”')+'" aria-label="'+T('快捷搜索')+'" autocomplete="off" spellcheck="false"><div class="cmd-list"></div><div class="cmd-ft"><span><kbd>↑</kbd> <kbd>↓</kbd> '+T('选择')+'</span><span><kbd>'+T('回车')+'</kbd> '+T('打开')+'</span><span><kbd>Esc</kbd> '+T('关闭')+'</span></div></div></div>');
var input=$('input',cmd),box=$('.cmd-list',cmd);
function draw(){list=commands(input.value.trim()).slice(0,30);i=0;box.innerHTML=list.map(function(c,n){return '<button type="button" class="cmd-item" data-n="'+n+'">'+(c.dot?'<i class="dot '+c.dot+'"></i>':'')+'<span>'+h(c.t)+'</span><small>'+h(c.s)+'</small></button>'}).join('')||'<div class="mut" style="padding:12px">'+T('没有匹配项')+'</div>';mark()}
function mark(){$$('.cmd-item',box).forEach(function(b,n){b.classList.toggle('on',n===i);if(n===i)b.scrollIntoView({block:'nearest'})})}
function run(n){var c=list[n];if(!c)return;closeCmd();c.run()}
input.oninput=draw;input.onkeydown=function(e){if(e.isComposing)return;if(e.key==='ArrowDown'){e.preventDefault();i=Math.min(i+1,list.length-1);mark()}else if(e.key==='ArrowUp'){e.preventDefault();i=Math.max(i-1,0);mark()}else if(e.key==='Enter'){e.preventDefault();run(i)}};
cmd.onclick=function(e){e.stopPropagation();var b=e.target.closest('.cmd-item');if(b)run(+b.dataset.n);else if(e.target===cmd)closeCmd()};
document.body.appendChild(cmd);draw();input.focus()})}

/* ---------- 顶部状态、侧栏数字、标签页标题和图标（所有页面） ---------- */
var iconSig='';
function favicon(color,n){var sig=color+n;if(sig===iconSig)return;iconSig=sig;var c=document.createElement('canvas');c.width=c.height=64;var g=c.getContext('2d');
g.fillStyle='#1b1d21';g.beginPath();if(g.roundRect)g.roundRect(0,0,64,64,15);else g.rect(0,0,64,64);g.fill();
g.strokeStyle='#ededef';g.lineWidth=5;g.lineJoin=g.lineCap='round';g.strokeRect(14,16,36,24);g.beginPath();g.moveTo(24,49);g.lineTo(40,49);g.stroke();
g.fillStyle=color;g.beginPath();g.arc(48,48,n?16:11,0,7);g.fill();
if(n){g.fillStyle='#fff';g.font='bold 22px sans-serif';g.textAlign='center';g.textBaseline='middle';g.fillText(n>9?'9+':n,48,49)}
var l=$('link[rel=icon]')||document.head.appendChild(el('<link rel="icon">'));l.href=c.toDataURL()}
// 一句话总状态：[短句, 长句, 样式]
function overall(){var all=state.svcs,bad=count(all,'bad'),warn=count(all,'warn'),unk=count(all,'unk');
if(stale)return [T('连接中断'),T('连不上控制台'),'warn'];if(bad)return [T('{0} 个异常',bad),T('{0} 个服务异常',bad),'bad'];if(all.length&&unk===all.length)return [T('检测中'),T('检测中'),''];
var hw=state.hw||[];if(hw.length)return [hw[0],warn?T('{0} 个服务不稳定，{1}',warn,hw.join(T('、'))):T('服务正常，{0}',hw.join(T('、'))),'warn'];
if(warn)return [T('{0} 个不稳定',warn),T('全部在线，{0} 个不稳定',warn),'warn'];return all.length?[T('全部正常'),T('服务全部正常'),'ok']:[T('运行正常'),T('运行正常'),'ok']}
function drawStatus(){if(!state)return;var o=overall(),sum=$('#sum'),bad=count(state.svcs,'bad');
if(sum){sum.className='sum '+o[2];sum.textContent=o[0]}
document.title=(stale?T('连接中断')+' · ':bad?T('（{0} 异常）',bad):'')+SITE.name;
favicon(stale?'#e0a33a':bad?'#f0625f':o[2]==='warn'?'#e0a33a':o[2]==='ok'?'#45b97c':'#71757f',stale?0:bad)}
// 合在一页的几个服务里状态最差的那个
function famWorst(id){return byRank(state.svcs.filter(function(s){return s.id===id||s.fam===id}))[0]}
function drawNav(){var v={};
var m=svc('mlx');if(m)v.mlx=m.status==='bad'?[T('异常'),'bad']:[m.sleep?T('休眠'):m.status==='unk'?'':T('正常')];Object.keys(state.nav||{}).forEach(function(k){v[k]=state.nav[k]});if(priv.nav)priv.nav(state,v,svc);
$$('[data-nav]').forEach(function(e){var x=v[e.dataset.nav]||[''];e.textContent=x[0];e.className=x[1]||''});
var ids=state.svcs.filter(function(s){return !s.fam}).map(function(s){return s.id}).sort().join();
if(navIds===null)navIds=$$('#nav [data-id]').map(function(e){return e.dataset.id}).sort().join();
if(ids!==navIds){navIds=ids;var p=$('#svc');fetch('/api/nav?tab='+document.body.className.replace(/^p-/,'')+(p?'&id='+p.dataset.id:''),{credentials:'same-origin'}).then(function(r){return r.ok?r.text():''}).then(function(t){if(!t)return;var shut=$$('#nav .ng.shut').map(function(e){return e.dataset.g});$('#nav').innerHTML=t;$$('#nav .ng').forEach(function(e){e.classList.toggle('shut',shut.indexOf(e.dataset.g)>=0)});drawNav()}).catch(function(){});return}
$$('#nav [data-st]').forEach(function(e){var s=famWorst(e.dataset.st),x=!s?['','']:s.status==='bad'?[T('异常'),'bad']:s.running?[T('执行中'),'']:s.status==='warn'?[T('不稳定'),'warn']:['',''];e.textContent=x[0];e.className=x[1]});
$$('#nav .ng').forEach(function(g){var n=0;$$('[data-id]',g).forEach(function(a){var s=famWorst(a.dataset.id),b=s&&s.status==='bad';if(b)n++;a.classList.toggle('isbad',!!b)});var e=$('.ng-hd em',g);e.textContent=n?T('{0} 个异常',n):'';e.className=n?'bad':''});
// 手机上导航是横的：状态字填进去会把当前项挤出屏幕，第一次填完再对齐一次
if(!navFit){navFit=true;var nv=$('#nav'),on=$('.on',nv);if(on&&innerWidth<=760)nv.scrollLeft+=on.getBoundingClientRect().left-(innerWidth-on.offsetWidth)/2}}
var navFit=false;
var navIds=null,side=$('.side');if(side)window.addEventListener('pagehide',function(){try{sessionStorage.setItem('navy',side.scrollTop)}catch(e){}});

/* ---------- 首页 ---------- */
var floor=-1,query='',filter='all',view=urlGet('view',/^(brief|list|office)$/),open_={},allEvents=false,allAlerts=false,roomBox=null,roomName=null,officeSig='',listHTML='';
function eventBox(ev){var box=$('#evlist'),top=box.scrollTop;box.innerHTML=ev.slice(0,allEvents?60:6).map(function(e){return '<li class="'+h(e.type)+'"'+(svc(e.id)?' data-open="'+h(e.id)+'" tabindex="0" role="button"':'')+'>'+eventHTML(e,true)+'</li>'}).join('')||'<li class="empty">'+T('还没有记录')+'</li>';box.scrollTop=top;
var more=$('#evmore');more.hidden=ev.length<=6;more.textContent=allEvents?T('收起'):T('全部 {0} 条',ev.length)}
var pastM=null,dayD=null,healed={};
// 回看时把每个服务换成当时的状态，列表和办公室不用另写一套
function pastState(){return Object.assign({},state,{svcs:state.svcs.map(function(s){var d=pastM.downs.filter(function(x){return x.id===s.id})[0];return Object.assign({},s,d?{status:'bad',detail:d.msg||T('中断'),since:d.start,sleep:'',word:'',off:false}:{status:'ok',detail:'',sleep:'',word:'',off:false,running:false})})})}
function drawPastHead(){var m=pastM,n=m.downs.length,hd=$('#headline'),names=m.downs.slice(0,2).map(function(d){var s=svc(d.id);return s?s.short:d.name}).join(T('、'));
hd.className='headline '+(n?'bad':m.row?'ok':'');hd.lastElementChild.innerHTML='<time>'+when(m.t)+'</time>'+h(n?(n>2?T('{0} 个服务中断',n):T('{0} 中断',names)):m.restart?T('重启 {0}##记录',m.restart.name):m.row?T('服务正常'):T('没有记录'));
var d=m.downs[0];$('#subline').textContent=d?(d.msg?d.msg+' · ':'')+(d.end?T('共中断 {0}',dur(d.end-d.start)):T('到现在还没恢复')):T('{0}前',dur(Math.round((state.now-m.t)/60)*60))}
function drawHome(){if(!state)return;document.body.classList.toggle('past',!!pastM);var real=state;
if(pastM){drawPastHead();state=pastState()}else drawHead1();
try{drawList();if(curView()==='office')drawOffice()}finally{state=real}markSel()}
function drawHead1(){var o=overall(),l=listed(state.svcs).filter(function(s){return !s.off&&!s.word}),n=l.length,on=n-count(l,'bad')-count(l,'unk'),y=state.sys,other=!!(window.mcLive&&mcLive.dev()),hd=$('#headline'); // 磁盘和开机时间是控制台这台的，看别的设备时不写

hd.className='headline '+o[2];hd.lastElementChild.textContent=o[1];
$('#subline').textContent=stale?T('数据停在 {0}，正在重连',hms(state.now)):[n?T('{0}/{1} 个服务在线',on,n):'',n?T('24 小时可用率 {0}',state.avg):'',other||y.disk<0?'':T('磁盘剩 {0} GB',Math.round(y.diskFree)),other||y.upDays<0?'':y.upDays?T('已开机 {0} 天',y.upDays):T('开机不到 1 天')].filter(Boolean).join(' · ')}
function redraw(){if(!state)return;drawStatus();drawNav();
if(dr&&dr.kind==='svc'){drawHead();if(dr.tab==='info')drawInfo()}
if(roomBox)drawRoom();if(window.mcSvc)mcSvc.draw();if(window.mcSide)mcSide.draw();
if(!isHome)return;
drawAlerts(state.svcs.filter(function(s){return s.status==='bad'}));eventBox(state.events);drawHome()}

function alertHTML(s){return '<div class="alert"><b>'+h(s.name)+'</b><span>'+h(s.detail)+(s.since?' · '+T('{0} 起',when(s.since)):'')+'</span><button type="button" data-open="'+h(s.id)+'">'+T('详情')+'</button>'+
(s.restart?'<button type="button" class="danger" data-restart="'+h(s.label)+'" data-name="'+h(s.name)+'"'+(busy[s.label]?' disabled':'')+'>'+(busy[s.label]?T('重启中…'):T('重启'))+'</button>':'')+'</div>'}
// 异常超过 3 个就合并成一条汇总，免得把整页顶下去
var alertSig='';
function healedHTML(){return Object.keys(healed).map(function(id){var s=svc(id);return s?'<div class="alert healed"><b>'+h(s.name)+'</b><span>'+(healed[id]?T('已恢复，中断 {0}',dur(healed[id])):T('已恢复'))+'</span></div>':''}).join('')}
function drawAlerts(bad){var box=$('#alerts'),out=alertsHTML(bad)+healedHTML();if(out!==alertSig){alertSig=out;box.innerHTML=out}}
function alertsHTML(bad){if(bad.length<=3)return bad.map(alertHTML).join('');
return '<div class="alert many"><b>'+T('{0} 个服务异常',bad.length)+'</b><div class="chips">'+bad.slice(0,8).map(function(s){return '<button type="button" data-open="'+h(s.id)+'">'+h(s.short)+'</button>'}).join('')+(bad.length>8?'<em>'+T('等')+'</em>':'')+'</div><button type="button" id="alertmore">'+(allAlerts?T('收起'):T('展开'))+'</button></div>'+(allAlerts?'<div class="alertlist">'+bad.map(alertHTML).join('')+'</div>':'')}

function matches(s){if(filter!=='all'&&s.status!==filter)return false;if(!query)return true;return (s.name+' '+s.short+' '+s.group+' '+T(s.group)+' '+(s.status==='bad'?s.detail:'')).toLowerCase().indexOf(query)>=0}
function searching(){return !!query||filter!=='all'}
function floorCount(f,fn){return f.rooms.reduce(function(a,r){return a+inGroup(r.group).filter(fn).length},0)}
function drawOffice(){var fl=state.floors,isBad=function(s){return s.status==='bad'},isWarn=function(s){return s.status==='warn'};
if(floor<0){floor=0;for(var i=0;i<fl.length;i++)if(floorCount(fl[i],isBad)){floor=i;break}}
if(floor>=fl.length)floor=0;
var tabs=$('#floors');tabs.hidden=fl.length<2;
tabs.innerHTML=fl.map(function(f,i){var b=floorCount(f,isBad);return '<button type="button" data-floor="'+i+'" class="'+(i===floor?'on':'')+(b?' bad':floorCount(f,isWarn)?' warn':'')+'" title="'+h(f.rooms.map(function(r){return T(r.group)}).join(T('、')))+'">'+(i+1)+'F<small>'+h(f.rooms.slice(0,2).map(function(r){return T(r.group)}).join('·')+(f.rooms.length>2?'…':''))+'</small>'+(searching()?'<small>'+T('匹配 {0}',floorCount(f,matches))+'</small>':b?'<em>'+b+'</em>':'')+'</button>'}).join('');
var rs=fl[floor].rooms,sig=floor+':'+rs.map(function(r){return r.group+r.seats.map(function(p){return p.id+'@'+p.l+','+p.t}).join()}).join('|');
// 座位没变就只改状态，不重建，动画不会一顿一顿
if(sig!==officeSig){officeSig=sig;var k=0;$('#people').innerHTML=rs.map(function(r){return '<button type="button" class="sign" data-room="'+h(r.group)+'" style="left:'+r.l+'%;top:'+r.t+'%"></button>'+r.seats.map(function(p){var s=svc(p.id),pos='left:'+p.l+'%;top:'+p.t+'%';
return '<button type="button" class="seat'+(p.mirror?' mir':'')+'" data-id="'+h(p.id)+'" data-open="'+h(p.id)+'" data-ok="'+h(p.img)+'" data-down="'+h(p.down)+'" style="'+pos+';width:'+p.w+'%;z-index:'+p.z+';--d:-'+(k++*137%900)+'ms" aria-label="'+h(s.name)+'"><img src="'+h(p.img)+'" alt=""></button><span class="tag" data-tag="'+h(p.id)+'" style="'+pos+'"><i></i>'+h(s.short)+'<em></em></span>'}).join('')}).join('')}
rs.forEach(function(r){var m=inGroup(r.group),b=count(m,'bad'),w=count(m,'warn'),sign=$('.sign[data-room="'+r.group+'"]');
if(sign){sign.className='sign '+(b?'bad':w?'warn':'ok')+(searching()&&!m.some(matches)?' dim':'');var seated=r.seats.filter(function(p){return svc(p.id).status==='bad'}).length;
sign.innerHTML='<b>'+h(T(r.group))+'</b><span>'+(m.length-b-count(m,'unk'))+'/'+m.length+(b?' · '+T('{0} 异常',b):'')+'</span>'+(r.more?'<em>+'+r.more+(b>seated?' · '+T('{0} 异常',b-seated):'')+'</em>':'')+'<i>›</i>';sign.title=T('查看{0}全部服务',T(r.group))}
r.seats.forEach(function(p){var s=svc(p.id),seat=$('.seat[data-id="'+p.id+'"]'),t=$('.tag[data-tag="'+p.id+'"]');if(!seat)return;var dim=searching()&&!matches(s);
seat.classList.toggle('bad',s.status==='bad');seat.classList.toggle('warn',s.status==='warn');seat.classList.toggle('unk',s.status==='unk');seat.classList.toggle('dim',dim);
var img=seat.firstElementChild,src=s.status==='bad'?p.down:p.img;if(img.getAttribute('src')!==src)img.setAttribute('src',src);
seat.title=T('{0}：{1}',s.name,label(s));seat.classList.toggle('asleep',look(s)==='sleep');t.className='tag '+s.status+(look(s)==='sleep'?' asleep':'')+(dim?' dim':'');t.lastElementChild.textContent=s.status==='bad'?'! '+(s.since&&!pastM?dur(state.now-s.since):T('异常')):''})});
// 同屏很多异常时只给最早的 3 个挂气泡，其余靠红光
$$('.tag.bad',$('#people')).forEach(function(t,i){t.classList.toggle('quiet',i>=3)})}
// 搜索时当前楼层没有匹配项就切到有的那层
function followSearch(){if(!searching()||floorCount(state.floors[floor],matches))return;for(var i=0;i<state.floors.length;i++)if(floorCount(state.floors[i],matches)){floor=i;return}}

function curView(){var v=view||store('view3');return v==='brief'||v==='office'?v:'list'}
/* 概要：有过中断的画成 24 小时的横条，其余只留名字 */
var LANES=6;
function laneHTML(s,l){var d=dayD,end=state.now,len=d.span,x=function(t){return Math.min(Math.max(1-(end-t)/len,0),1)*100},total=0,openD=null;l.forEach(function(e){total+=Math.min(e.end||end,end)-Math.max(e.start,end-len);if(!e.end)openD=e});
var hit=pastM&&pastM.downs.some(function(e){return e.id===s.id});
return '<div class="lane'+(hit?' hit':'')+'"><button type="button" class="ln" data-open="'+h(s.id)+'">'+h(s.short)+'</button><div class="lt">'+l.map(function(e){var a=x(e.start),b=e.end?x(e.end):100;return '<button type="button" data-at="'+Math.round(e.end?(e.start+Math.min(e.end,end))/2:Math.max(e.start,end-len)+60)+'" style="left:'+a.toFixed(2)+'%;width:'+(b-a).toFixed(2)+'%" title="'+h(e.end?T('{0} 起，中断 {1}',when(e.start),dur(e.end-e.start)):T('{0} 起，还没恢复',when(e.start)))+'" aria-label="'+T('回看 {0} {1} 的中断',h(s.name),when(e.start))+'"></button>'}).join('')+'</div><small class="'+(openD?'bad':'')+'">'+(openD?T('异常中'):l.length>1?T('{0} 次，共 {1}',l.length,dur(Math.max(Math.round(total),1))):T('中断 {0}',dur(Math.max(Math.round(total),1))))+'</small></div>'}
function briefHTML(all){if(!all.length)return '<p class="mut none">'+T('还没有服务。')+'<a href="/connect">'+T('去接入第一个')+'</a></p>';var by={},ids=[];if(dayD&&!searching())dayD.downs.forEach(function(e){if(!svc(e.id))return;if(!by[e.id]){by[e.id]=[];ids.push(e.id)}by[e.id].push(e)});
ids.sort(function(a,b){var o=function(i){return by[i].some(function(e){return !e.end})?0:1},z=function(i){return by[i][by[i].length-1].start};return o(a)-o(b)||z(b)-z(a)});
var cut=ids.length>LANES+1&&!open_._lanes,vis=cut?ids.slice(0,LANES):ids,rest=all.filter(function(s){return matches(s)&&(searching()||!by[s.id]&&(!s.fam||s.status==='bad'||s.status==='warn'))});
var fold=store('briefshut'),shut=!searching()&&(fold===null?innerWidth<=760:fold==='1'),groups=[];$$('#nav .ng').forEach(function(e){groups.push(e.dataset.g)});rest.forEach(function(s){if(groups.indexOf(s.area)<0)groups.push(s.area)});
return (ids.length?'<div class="lanes">'+vis.map(function(id){return laneHTML(svc(id),by[id])}).join('')+(ids.length>LANES+1?'<button type="button" class="link fold" data-fold="_lanes">'+(cut?T('另外 {0} 个也中断过',ids.length-LANES):T('收起'))+'</button>':'')+'</div>':'')+
(rest.length?(searching()?'':'<button type="button" class="link calm" data-calm aria-expanded="'+!shut+'"><i class="dot '+(count(rest,'bad')?'bad':count(rest,'warn')?'warn':'ok')+'"></i>'+(ids.length?T('其余 {0} 个，24 小时内没有中断',rest.length):T('{0} 个，24 小时内没有中断',rest.length))+ic('chev')+'</button>')+
(shut?'':groups.map(function(g){var a=byRank(rest.filter(function(s){return s.area===g}));return a.length?'<div class="brow"><span>'+h(T(g))+'</span><div>'+a.map(tileHTML).join('')+'</div></div>':''}).join('')):ids.length?'':'<p class="mut none">'+T('没有匹配的服务')+'</p>')}
// 常用操作直接放在行上，平时压暗，指到才亮；没有的功能留空位，列才对得齐
function rowActs(s){var none='<span class="ab"></span>',n=h(s.name);
function btn(cls,icon,title,attrs){return '<button type="button" class="ab '+cls+'" title="'+title+'" aria-label="'+title+' '+n+'" '+attrs+'>'+ic(icon)+'</button>'}
return '<span class="acts">'+(s.label?btn('','log',T('日志'),'data-log="'+h(s.label)+'" data-name="'+n+'"'):none)+
(s.probe?btn(checking[s.id]?'spin':'','zap',T('立即检查'),'data-check="'+h(s.id)+'"'+(checking[s.id]?' disabled':'')):none)+
(s.restart?btn('rs'+(busy[s.label]?' spin':''),'restart',T('重启'),'data-restart="'+h(s.label)+'" data-name="'+n+'"'+(busy[s.label]?' disabled':'')):none)+
(s.link&&!s.page?'<a class="ab" href="'+h(s.link)+'" target="_blank" rel="noopener" title="'+T('打开网页')+'" aria-label="'+T('打开 {0}',n)+'">'+ic('ext')+'</a>':'<a class="ab" href="'+h(s.home)+'" title="'+T('进入页面')+'" aria-label="'+T('进入 {0}',n)+'">'+ic('layout')+'</a>')+'</span>'}
function mval(m){return m.num===undefined||m.num===null?h(m.text):h(String(Math.round(m.num*100)/100))+(m.unit?' '+h(m.unit):'')}
function rowNote(s){if(s.status==='bad')return h(s.detail);if(s.metrics&&s.metrics.length)return s.metrics.slice(0,2).map(function(m){return h(m.name)+' '+mval(m)}).join(' · ');return s.word?h(s.sleep):s.off?T('离线'):look(s)==='sleep'?T('休眠中，用到时自动加载'):h(s.detail)}
function rowName(s){return s.famName||s.short}
function rowHTML(s){return '<div class="row '+s.status+'" tabindex="0" role="button" data-open="'+h(s.id)+'" data-row="'+h(s.id)+'"><i class="dot '+look(s)+'"></i><span class="nm">'+h(rowName(s))+(s.muted?' '+ic('bell'):'')+'</span><span class="nt">'+rowNote(s)+'</span><span class="bars" aria-hidden="true">'+s.bars.slice(-30).map(function(b){return '<u class="'+b.c+'"></u>'}).join('')+'</span><small>'+(s.status==='unk'?T('检测中'):h(s.up||'—'))+'</small>'+rowActs(s)+'</div>'}
function tileHTML(s){return '<button type="button" class="chipsvc '+s.status+'" data-open="'+h(s.id)+'" data-row="'+h(s.id)+'" title="'+h(T('{0}：{1}',s.name,label(s))+(s.detail?' · '+s.detail:''))+'"><i class="dot '+look(s)+'"></i><span>'+h(rowName(s))+'</span></button>'}
function drawList(){var all=state.svcs,v=curView();
$('#filter').innerHTML=[['all',T('全部'),listed(all).length],['bad',T('异常'),count(all,'bad')],['warn',T('不稳定'),count(all,'warn')]].map(function(f){return f[0]==='all'||f[2]||filter===f[0]?'<button type="button" data-filter="'+f[0]+'" class="'+(filter===f[0]?'on ':'')+f[0]+'">'+f[1]+' <b>'+f[2]+'</b></button>':''}).join('');
$$('#view button').forEach(function(b){b.classList.toggle('on',b.dataset.view===v)});
var list=$('#list');$('#stage').hidden=v!=='office';list.hidden=v==='office';if(v==='office')return;
if(v==='brief'){list.className='groups brief';var bh=briefHTML(all);if(bh!==listHTML){listHTML=bh;var fo=document.activeElement,fk=fo&&list.contains(fo)&&(fo.dataset.row||fo.dataset.at||fo.dataset.open);list.innerHTML=bh;if(fk){var fe=$('[data-row="'+fk+'"],[data-at="'+fk+'"],[data-open="'+fk+'"]',list);if(fe)fe.focus({preventScroll:true})}}return}
var groups=[];$$('#nav .ng').forEach(function(e){groups.push(e.dataset.g)});all.forEach(function(s){if(groups.indexOf(s.area)<0)groups.push(s.area)});var inGroup=function(g){return all.filter(function(s){return s.area===g})};
// 服务很多时，有异常和不稳定的组排到前面
if(all.length>40)groups=byRank(groups.map(function(g){var m=inGroup(g);return {g:g,status:count(m,'bad')?'bad':count(m,'warn')?'warn':'ok'}})).map(function(x){return x.g});
var focus=document.activeElement&&document.activeElement.dataset?document.activeElement.dataset.row:null;
list.className='groups '+v;
var first=true,html=groups.map(function(g){var m=inGroup(g),a=byRank(m.filter(function(s){return matches(s)&&(!s.fam||searching()||s.status==='bad'||s.status==='warn')}));if(!a.length)return '';var b=count(m,'bad');
var head='<h3>'+h(T(g))+'<em class="'+(b?'bad':'')+'">'+(searching()?T('匹配 {0}',a.length):b?T('{0} 个异常',b):m.filter(function(s){return !s.fam}).length)+'</em></h3>';
var need=Math.max(GROUP_MAX,b),cut=!searching()&&!open_[g]&&a.length>need+1;
if(first){first=false;head=head.replace('</h3>','<small class="uph"><span>'+T('最近 30 次检查')+'</span><span>'+T('{0} 小时',24)+'</span></small></h3>')}
return '<section>'+head+(cut?a.slice(0,need):a).map(rowHTML).join('')+(a.length>GROUP_MAX+1&&!searching()?'<button type="button" class="link fold" data-fold="'+h(g)+'">'+(cut?T('展开其余 {0} 个',a.length-need):T('收起'))+'</button>':'')+'</section>'}).join('')||'<p class="mut none">'+T('没有匹配的服务')+'</p>';
if(html===listHTML)return;listHTML=html;list.innerHTML=html;
if(focus){var f=$('[data-row="'+focus+'"]',list);if(f)f.focus({preventScroll:true})}}
function markSel(){var id=dr&&dr.kind==='svc'?dr.id:'';$$('.seat,.row,.chipsvc').forEach(function(e){e.classList.toggle('sel',!!id&&e.dataset.open===id)})}

/* 房间视图：一个分组的全员，人再多也放得下 */
function closeRoom(){if(roomBox){roomBox.remove();roomBox=null;roomName=null}}
function openRoom(g){closeRoom();roomName=g;roomBox=el('<div class="shade low"><div class="room" role="dialog" aria-modal="true"><div class="dh"><b></b><input type="search" placeholder="'+T('搜索这个房间')+'" aria-label="'+T('搜索这个房间')+'"><button type="button" class="x" aria-label="'+T('关闭')+'">'+ic('x')+'</button></div><div class="people"></div></div></div>');
roomBox.onclick=function(e){if(e.target===roomBox||e.target.closest('.x')){e.stopPropagation();closeRoom()}};$('input',roomBox).oninput=drawRoom;document.body.appendChild(roomBox);drawRoom();$('.x',roomBox).focus()}
function drawRoom(){if(!roomBox)return;var m=inGroup(roomName),q=$('input',roomBox).value.trim().toLowerCase(),a=byRank(m.filter(function(s){return !q||(s.name+' '+s.short).toLowerCase().indexOf(q)>=0}));
$('.dh b',roomBox).textContent=T(roomName)+' · '+T('{0} 个服务',m.length)+(count(m,'bad')?' · '+T('{0} 个异常',count(m,'bad')):'');
var box=$('.people',roomBox),top=box.scrollTop;box.innerHTML=a.map(function(s){return '<button type="button" class="person '+s.status+'" data-open="'+h(s.id)+'"><img loading="lazy" src="'+h(s.img)+'" alt=""><span><i class="dot '+s.status+'"></i><b>'+h(s.short)+'</b></span><small>'+(s.status==='bad'?h(s.detail):label(s)+(s.up?' · '+h(s.up):''))+'</small></button>'}).join('')||'<p class="mut">'+T('没有匹配的服务')+'</p>';box.scrollTop=top}

// 刚恢复的服务：告警条转绿，写明断了多久，几秒后收起
function heal(was){if(!isHome||!was)return;var any=false;was.svcs.forEach(function(o){if(o.status!=='bad')return;var s=svc(o.id);if(!s||s.status!=='ok'&&s.status!=='warn')return;var e=state.events.filter(function(e){return e.type==='up'&&e.id===o.id})[0];any=true;healed[o.id]=e?e.dur||0:0;setTimeout(function(){delete healed[o.id];redraw()},5000)});
var changed=any||state.svcs.some(function(s){var o=was.svcs.filter(function(x){return x.id===s.id})[0];return o&&o.status!==s.status});if(changed&&window.mcDay)mcDay.reload()}
var polling=false,again=false;
function poll(force){if(document.hidden&&!force)return;if(polling){again=again||!!force;return}polling=true;getJSON('/api/state').then(function(j){var was=state;state=j;stale=false;heal(was);redraw();if(dr&&dr.kind==='svc'&&dr.tab==='info')loadInfo()}).catch(function(){if(state){stale=true;redraw()}}).finally(function(){polling=false;if(again){again=false;poll(true)}})}

/* ---------- 事件 ---------- */
document.addEventListener('click',function(e){var t=e.target,b;
if(modal&&modal.contains(t))return;
if(t.closest('[data-close]')){closeDrawer();return}
if(dr&&(b=t.closest('[data-tab]'))){showTab(b.dataset.tab);return}
if((b=t.closest('[data-t]'))&&b.closest('.viz')){var vz=b.closest('.viz'),tip=$('.tip',vz),was=b.classList.contains('on');if(tip&&tip.dataset.d===undefined)tip.dataset.d=tip.textContent;$$('[data-t].on',vz).forEach(function(x){x.classList.remove('on')});if(!was)b.classList.add('on');tipBack(vz);return}
if(b=t.closest('[data-ng]')){b.parentNode.classList.toggle('shut');store('navshut',JSON.stringify($$('#nav .ng.shut').map(function(e){return e.dataset.g})));return}
if(b=t.closest('[data-more]')){b.parentNode.classList.add('all');return}
if(b=t.closest('[data-go]')){if(!t.closest('button'))return void(location.href=b.dataset.go)}
if(t.closest('[data-cmd]')){openCmd();return}
if(b=t.closest('[data-act]')){runAct(b.dataset.svc,b.dataset.act);return}
if(b=t.closest('[data-mute]')){var ms=svc(b.dataset.mute);if(ms)mute(ms.id,ms.name,ms.muted);return}
if(b=t.closest('[data-unlink]')){unlink(b.dataset.unlink,window.cnReload);return}
if(b=t.closest('[data-check]')){checkNow(b.dataset.check);return}
if(b=t.closest('[data-log]')){openLog(b.dataset.log,b.dataset.name);return}
if(b=t.closest('[data-restart]')){restart(b.dataset.restart,b.dataset.name,b.dataset.note||'');return}
if(t.closest('a'))return;
if(b=t.closest('[data-at]')){if(window.mcDay)mcDay.go(+b.dataset.at);return}
if(b=t.closest('[data-calm]')){store('briefshut',b.getAttribute('aria-expanded')==='true'?'1':'0');drawHome();return}
if(b=t.closest('[data-open]')){openSvc(b.dataset.open);return}
if(!isHome)return;
if(b=t.closest('[data-floor]')){floor=+b.dataset.floor;redraw();return}
if(b=t.closest('[data-filter]')){filter=b.dataset.filter;followSearch();redraw();return}
if(b=t.closest('[data-view]')){view=b.dataset.view;store('view3',view);urlSet('view',view);redraw();return}
if(b=t.closest('[data-fold]')){open_[b.dataset.fold]=!open_[b.dataset.fold];drawHome();return}
if(b=t.closest('[data-room]')){openRoom(b.dataset.room);return}
if(t.closest('#alertmore')){allAlerts=!allAlerts;redraw();return}
if(t.closest('#evmore')){allEvents=!allEvents;redraw()}},false);
// 色条、热力格：指着就显示，移开恢复；点一下才留住
function tipBack(v){var tip=$('.tip',v),on=$('[data-t].on',v);if(tip)tip.textContent=on?on.dataset.t:tip.dataset.d||''}
function cellOf(n){return n&&n.closest?n.closest('.viz [data-t]'):null}
document.addEventListener('pointerover',function(e){var b=e.pointerType==='touch'?null:cellOf(e.target),tip=b&&$('.tip',b.closest('.viz'));if(!tip)return;if(tip.dataset.d===undefined)tip.dataset.d=tip.textContent;tip.textContent=b.dataset.t});
document.addEventListener('pointerout',function(e){var b=e.pointerType==='touch'?null:cellOf(e.target);if(b&&!cellOf(e.relatedTarget))tipBack(b.closest('.viz'))});
document.addEventListener('keydown',function(e){var t=e.target,typing=/^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName)||t.isContentEditable;
if((e.metaKey||e.ctrlKey)&&e.key.toLowerCase()==='k'){e.preventDefault();if(cmd)closeCmd();else openCmd();return}
if(e.key==='Escape'){if(e.isComposing)return;if(modal)modal.close();else if(cmd)closeCmd();else if(dr)closeDrawer();else if(roomBox)closeRoom();else if(t.id==='q'){t.value='';query='';redraw();t.blur()}return}
if(e.key==='Tab'){var box=modal||cmd||(dr&&dr.box)||roomBox;if(box&&box.nodeType){var f=$$('a[href],button,input,select,textarea,summary,[tabindex="0"]',box).filter(function(x){return !x.disabled&&x.getClientRects().length});if(f.length){var a=document.activeElement,i=f.indexOf(a);if(!box.contains(a)||e.shiftKey&&i<=0||!e.shiftKey&&i===f.length-1){e.preventDefault();f[e.shiftKey?f.length-1:0].focus()}}}return}
if(e.key==='/'&&!typing&&!e.metaKey&&!e.ctrlKey&&!modal&&!cmd){e.preventDefault();if(isHome&&!dr&&!roomBox)$('#q').focus();else openCmd();return}
if((e.key==='Enter'||e.key===' ')&&t.matches&&t.matches('[role=button]')){if(t.dataset.open){e.preventDefault();openSvc(t.dataset.open)}else if(t.dataset.go)location.href=t.dataset.go}});
document.addEventListener('submit',function(e){var f=e.target;if(!f.dataset.confirm||f.dataset.yes)return;e.preventDefault();ask(f.dataset.confirm,'',f.dataset.ok||T('确定')).then(function(y){if(y){f.dataset.yes='1';f.submit()}})});
// 指着某一行时，办公室里对应的员工亮起来
var listBox=$('#list');if(listBox){var lit=function(e){var r=e.target.closest('[data-row]'),id=r?r.dataset.row:'';$$('.seat').forEach(function(s){s.classList.toggle('hl',s.dataset.id===id)})};listBox.addEventListener('mouseover',lit);listBox.addEventListener('mouseleave',function(){$$('.seat.hl').forEach(function(s){s.classList.remove('hl')})})}
var qbox=$('#q');if(qbox)qbox.addEventListener('input',function(){query=qbox.value.trim().toLowerCase();followSearch();redraw()});
function fromHash(){var m=/^#s=([\w-]+)$/.exec(location.hash);if(m){if(svc(m[1]))openSvc(m[1]);else note(T('没有这个服务，可能已经移除'),'')}else if(location.hash==='#res')openRes()}
addEventListener('hashchange',function(){if(state)fromHash()});
if(isHome){redraw();fromHash()}else{getJSON('/api/state').then(function(j){state=j;redraw();fromHash()}).catch(function(){})}
setInterval(poll,30000);document.addEventListener('visibilitychange',function(){if(!document.hidden)poll()});
// 卡片上的光跟着鼠标走
if(matchMedia('(hover:hover)').matches)document.addEventListener('pointermove',function(e){var c=e.target.closest&&e.target.closest('.mtile,.panel,.chart,.card');if(!c)return;var r=c.getBoundingClientRect();c.style.setProperty('--mx',e.clientX-r.left+'px');c.style.setProperty('--my',e.clientY-r.top+'px')},{passive:true});
})();
