// 监控中心：左边大画面，右边缩略图。点了才拉流；单次最长 10 分钟，切到后台就停。
(function(){
var M=window.mc,root=document.querySelector('#cams');if(!M||!root)return;
var h=M.h,P=window.mcPriv||{},LIMIT=600000,list=[],removed=[],tiles={},shots={},off={},big=null,timer=null,loaded=false,err='';
function $(s,r){return (r||root).querySelector(s)}
var stage=$('.cstage'),thumbs=$('.cthumbs'),info=$('.cinfo'),bar=$('.ctools');
var wall=M.urlGet('v',/^wall$/)==='wall'||location.hash==='#wall',sel=M.urlGet('cam',/^.{1,80}$/)||M.store('cam.sel')||'';
var q={one:M.store('cam.one')!=='sd',wall:M.store('wallhd')==='1'};
(M.store('walloff')||'').split(',').forEach(function(i){if(i)off[i]=1});
function cam(id){return list.filter(function(c){return c.id===id})[0]}
function hd(){return wall?q.wall:q.one}
function shown(){return wall?list.filter(function(c){return !off[c.id]}):[cam(sel)].filter(Boolean)}

/* ---------- 截图：进页面只拿上次存下的，不连摄像头 ---------- */
function setShot(id,s){if(!s)return;var o=shots[id];if(o)URL.revokeObjectURL(o.url);shots[id]=s;
[].forEach.call(root.querySelectorAll('img[data-shot="'+CSS.escape(id)+'"]'),function(i){i.src=s.url;i.hidden=false});stamp()}
function stamp(){[].forEach.call(root.querySelectorAll('[data-age]'),function(e){var s=shots[e.dataset.age];e.textContent=s?M.age(s.at):''})}
function fresh(id,b){var c=cam(id);b.disabled=true;M.shot(id,'fresh').then(function(s){setShot(id,s)}).catch(function(){M.note(T('{0}：拿不到画面',c.name),'bad')}).then(function(){if(b.isConnected)b.disabled=false})}
// 停下时把最后一帧留在原位，不闪回旧截图
function freeze(id,v){if(!v||!v.videoWidth)return;try{var c=document.createElement('canvas'),k=Math.min(1,960/v.videoWidth);c.width=v.videoWidth*k;c.height=v.videoHeight*k;c.getContext('2d').drawImage(v,0,0,c.width,c.height);c.toBlob(function(b){if(b)setShot(id,{url:URL.createObjectURL(b),at:Date.now()/1000})},'image/jpeg',.8)}catch(e){}}

/* ---------- 画面 ---------- */
function mode(t,m,text){t.el.dataset.m=m;t.msg.innerHTML=m==='live'?'':m==='wait'?'<i class="cring"></i><span>'+T('连接中…')+'</span>':M.ic('play')+(text?'<span>'+h(text)+'</span>':'');t.msg.setAttribute('aria-label',m==='idle'?T('观看 {0}',t.cam.name):'')}
function stop(id,text,keep){var t=tiles[id];if(!t)return;if(t.player){if(!keep)freeze(id,t.player.video);t.player.stop();t.player=null}mode(t,'idle',text)}
function play(id,low){var t=tiles[id];if(!t)return;if(t.player){t.player.stop();t.player=null}var c=cam(id)||t.cam;low=c.sub&&(low||!(hd()||big===id));mode(t,'wait');
var me=t.player=window.camPlay(t.screen,id,{sub:low,hevc:c.hevc,on:function(s){if(t.player!==me)return;if(s==='live'){mode(t,'live')}else if(!low&&c.sub){M.note(T('{0}：高清放不了，已换成流畅',c.name),'');play(id,true)}else{t.player=null;mode(t,'idle',T('没连上，点击重试'))}drawInfo()}});arm();drawInfo()}
function arm(){clearTimeout(timer);timer=setTimeout(function(){stopAll(T('已连续播放 10 分钟，点击继续'))},LIMIT)}
function stopAll(text){clearTimeout(timer);Object.keys(tiles).forEach(function(k){if(tiles[k].player)stop(k,text)});drawInfo()}
function playing(){return Object.keys(tiles).some(function(k){return tiles[k].player})}
function build(go){var on=shown(),ids=on.map(function(c){return c.id});if(big&&ids.indexOf(big)<0)big=null;
Object.keys(tiles).forEach(function(k){if(ids.indexOf(k)<0){stop(k);tiles[k].el.remove();delete tiles[k]}});
[].forEach.call(stage.querySelectorAll('.cnone'),function(e){e.remove()});
on.forEach(function(c,i){if(!tiles[c.id]){var s=shots[c.id],e=M.el('<div class="ctile" style="--i:'+i+'"><img alt="" data-shot="'+h(c.id)+'"'+(s?' src="'+s.url+'"':' hidden')+'><div class="screen"></div><button type="button" class="cmsg"></button><span class="ccap">'+h(c.name)+'</span></div>');e.dataset.id=c.id;tiles[c.id]={el:e,screen:e.querySelector('.screen'),msg:e.querySelector('.cmsg'),cam:c};mode(tiles[c.id],'idle')}stage.appendChild(tiles[c.id].el)});
if(!on.length)stage.appendChild(M.el('<div class="cnone">'+(err?'<b>'+T('连不上 go2rtc')+'</b><span>'+h(err)+'</span>':!loaded?'<span>'+T('读取中…')+'</span>':list.length?'<span>'+T('在旁边选要一起看的画面')+'</span>':'<b>'+T('还没有摄像头')+'</b><button type="button" class="p" data-do="add">'+T('添加摄像头')+'</button>')+'</div>'));
layout();if(go)on.forEach(function(c){if(!tiles[c.id].player&&(!big||big===c.id))play(c.id)})}
function layout(){var n=big?1:Object.keys(tiles).length;stage.dataset.n=Math.min(n,9);stage.classList.toggle('wall',wall);stage.classList.toggle('solo',!!big);Object.keys(tiles).forEach(function(k){tiles[k].el.hidden=!!big&&big!==k})}
// 放大时只播这一路的高清，其余停掉省带宽；还原后接着播原来那些
function enlarge(id){var back=big===id;big=back?null:id;layout();Object.keys(tiles).forEach(function(k){if(!back&&k!==id)stop(k)});if(back)Object.keys(tiles).forEach(function(k){if(k!==id||!q.wall&&cam(id).sub)play(k)});else if(!q.wall&&cam(id).sub||!tiles[id].player)play(id);drawInfo()}

/* ---------- 缩略图、工具栏、说明 ---------- */
function drawThumbs(){thumbs.innerHTML=list.map(function(c){var s=shots[c.id],on=wall?!off[c.id]:c.id===sel;return '<button type="button" class="cth'+(on?' on':'')+'" data-id="'+h(c.id)+'" aria-pressed="'+on+'"><span class="cpic"><img alt="" data-shot="'+h(c.id)+'"'+(s?' src="'+s.url+'"':' hidden')+'>'+M.ic('video')+'</span><span class="cnm"><b><i class="dot '+(c.active?c.state:'')+'"></i>'+h(c.name)+'</b><small data-age="'+h(c.id)+'"></small></span></button>'}).join('');stamp()}
function drawBar(){var has=list.some(function(c){return c.sub});$('.cmode').innerHTML=[['one',T('单路')],['wall',T('全部')]].map(function(x){var on=(x[0]==='wall')===wall;return '<button type="button" data-mode="'+x[0]+'" class="'+(on?'on':'')+'" aria-pressed="'+on+'">'+x[1]+'</button>'}).join('');$('.cmode').hidden=list.length<2;
$('.cq').hidden=!has;$('.cq').innerHTML=[['sd',T('流畅')],['hd',T('高清')]].map(function(x){var on=(x[0]==='hd')===hd();return '<button type="button" data-q="'+x[0]+'" class="'+(on?'on':'')+'" aria-pressed="'+on+'">'+x[1]+'</button>'}).join('');$('.cfull').hidden=!list.length;
$('.csum').textContent=err?T('连不上'):loaded?T('{0} 路，点开才连接',list.length):''}
function drawInfo(){var c=cam(big||sel),live=playing();if(!list.length){info.innerHTML='';return}
var act='<button type="button" class="'+(live?'':'p')+'" data-do="'+(live?'stop':'play')+'">'+M.ic(live?'stop':'play')+(live?T('停止'):wall?T('全部播放'):T('观看'))+'</button>',t;
if(wall&&!big)t='<div class="ct"><b>'+T('一起看 {0} 路',shown().length)+'</b><small>'+T('点画面放大，再点还原')+'</small></div>'+act;
else if(c)t='<div class="ct"><b>'+h(c.name)+'</b><small>'+[c.codec,c.rate,c.viewers.length?T('在看：{0}',c.viewers.join(T('、'))):T('没有人在看')].filter(Boolean).map(h).join(' · ')+'</small></div>'+act+'<button type="button" data-do="shot">'+M.ic('refresh')+T('截一张')+'</button>'+(c.addrs.length?'<button type="button" data-do="addr">'+M.ic('link')+T('播放地址')+'</button>':'')+'<button type="button" class="ib" data-do="rename" title="'+T('改名')+'" aria-label="'+T('改名')+'">'+M.ic('edit')+'</button><button type="button" class="ib d" data-do="del" title="'+T('删除')+'" aria-label="'+T('删除')+'">'+M.ic('trash')+'</button>';
if(info.was!==t){info.was=t;info.innerHTML=t}}
function drawGone(){var e=$('.cgone');e.hidden=!removed.length;if(removed.length)e.innerHTML='<summary>'+T('删掉的摄像头（{0}）',removed.length)+'</summary>'+removed.map(function(r){return '<div class="xrow still"><b>'+h(r.name)+'</b><span></span><button type="button" class="link" data-back="'+h(r.id)+'">'+T('恢复')+'</button></div>'}).join('')}
function save(){M.urlSet('v',wall?'wall':'');M.urlSet('cam',wall?'':sel);if(location.hash==='#wall')history.replaceState(null,'',location.pathname+location.search)}

/* ---------- 增删改 ---------- */
function act(url,data,wait,ok){var w=M.note(wait,'wait');return M.post(url,data).then(function(j){w.remove();if(j.error){M.note(j.error,'bad');return false}M.note(ok,'ok');if(j.id&&url!=='/cams/delete')sel=j.id;return load(true).then(function(){return true})}).catch(function(e){w.remove();M.note(T('结果未确认（{0}），请刷新页面',e.message),'bad');return false})}
function rename(c){var d=M.dialog(T('改名'),'<label>'+T('名称')+'<input type="text" maxlength="30" value="'+h(c.name)+'"></label><p class="mut">'+T('只改这里显示的名字，播放地址不变。')+'</p>',T('保存'),function(){var v=d.root.querySelector('input').value;d.close();act('/cams/rename',{id:c.id,name:v},T('正在保存…'),T('名称已保存'))});d.root.querySelector('input').select()}
function remove(c){M.ask(T('删除 {0}？',c.name),P.camDelNote||T('go2rtc 里的这一路也会删掉。之后可以在页面底部恢复。'),T('删除'),true).then(function(y){if(y){stop(c.id);act('/cams/delete',{id:c.id},T('正在删除…'),T('已删除 {0}',c.name))}})}
function addrs(c){var d=M.dialog(T('播放地址'),c.addrs.map(function(a,i){return '<div class="url"><span class="chip">'+h(a.name)+'</span><code>'+h(a.show)+'</code><button type="button" data-a="'+i+'">'+M.ic('copy')+T('复制')+'</button></div>'}).join('')+'<p class="mut">'+T('复制的地址里有密码，别发给别人。')+'</p>',T('关闭'),function(){d.close()},'wide nook');d.root.querySelector('.no').textContent=T('关闭');d.root.addEventListener('click',function(e){var b=e.target.closest('[data-a]');if(b)M.copy(c.addrs[+b.dataset.a].url,b)})}
function add(){var more=P.camAdd,tab=more?'more':'rtsp',x=null,d=M.dialog(T('添加摄像头'),(more?'<div class="seg"><button type="button" data-tab="more">'+h(more.name)+'</button><button type="button" data-tab="rtsp">'+T('RTSP 地址')+'</button></div>':'')+'<div class="addbody"></div>',T('添加'),submit,'wide'),body=d.root.querySelector('.addbody'),yes=d.root.querySelector('.yes');
function draw(){[].forEach.call(d.root.querySelectorAll('[data-tab]'),function(b){b.classList.toggle('on',b.dataset.tab===tab)});body.innerHTML='';yes.disabled=false;
if(tab==='more'){x=more.open(body,yes,M);return}
x={data:function(){var o={type:'rtsp'};['name','url','sub'].forEach(function(k){o[k]=body.querySelector('[name='+k+']').value});if(!o.url.trim()){body.querySelector('[name=url]').focus();return null}return o}};
body.innerHTML='<label>'+T('名称')+'<input type="text" name="name" maxlength="30" placeholder="'+T('例如：门口')+'"></label><label>'+T('RTSP 地址')+'<input type="text" name="url" placeholder="rtsp://user:password@192.168.1.20:554/…" autocomplete="off" spellcheck="false"></label><label>'+T('低清地址（可不填，一起看时更省带宽）')+'<input type="text" name="sub" placeholder="rtsp://…" autocomplete="off" spellcheck="false"></label>'}
function submit(){var o=x&&!yes.disabled&&x.data();if(!o)return;yes.disabled=true;act('/cams/add',o,T('正在添加…'),T('已添加摄像头')).then(function(ok){if(ok)d.close();else yes.disabled=false})}
d.root.addEventListener('click',function(e){var b=e.target.closest('[data-tab]');if(b){tab=b.dataset.tab;draw()}});draw()}

/* ---------- 点击 ---------- */
root.addEventListener('click',function(e){var b=e.target.closest('button,.ctile'),c=cam(big||sel);if(!b)return;var D=b.dataset;
if(b.closest('.ctile')&&!D.do){var id=b.closest('.ctile').dataset.id,t=tiles[id];if(!t.player){if(wall&&!big&&!playing())build(true);else play(id)}else if(wall)enlarge(id);return}
if(b.classList.contains('cth')){if(wall){if(off[D.id])delete off[D.id];else off[D.id]=1;M.store('walloff',Object.keys(off).join(','));var was=playing();build(was);drawThumbs();drawInfo()}else{sel=D.id;M.store('cam.sel',sel);save();build();play(sel);drawThumbs();drawInfo()}return}
if(D.mode){if((D.mode==='wall')===wall)return;var on=playing();wall=!wall;big=null;save();build(on);drawBar();drawThumbs();drawInfo();return}
if(D.q){var v=D.q==='hd';if(v===hd())return;q[wall?'wall':'one']=v;M.store(wall?'wallhd':'cam.one',wall?(v?'1':'0'):D.q);drawBar();Object.keys(tiles).forEach(function(k){if(tiles[k].player)play(k)});return}
if(D.back)return void act('/cams/restore',{id:D.back},T('正在恢复…'),T('已恢复'));
switch(D.do){case 'play':build(true);break;case 'stop':stopAll();break;case 'shot':fresh(c.id,b);break;case 'addr':addrs(c);break;case 'rename':rename(c);break;case 'del':remove(c);break;case 'add':add();break;
case 'full':var f=stage.requestFullscreen||stage.webkitRequestFullscreen,v1=stage.querySelector('video');if(document.fullscreenElement)document.exitFullscreen();else if(f)f.call(stage);else if(v1&&v1.webkitEnterFullscreen)v1.webkitEnterFullscreen();else M.note(T('先点开画面，再全屏'),'')}});

function load(rebuild){return M.getJSON('/cams/state').then(function(j){var first=!loaded,ids=list.map(function(c){return c.id}).join();loaded=true;err=j.error||'';if(!j.error){list=j.cams;removed=j.removed||[]}
if(!cam(sel))sel=list.length?list[0].id:'';var changed=rebuild||first||ids!==list.map(function(c){return c.id}).join();
if(changed){list.forEach(function(c){var t=tiles[c.id];if(t){t.cam=c;t.el.querySelector('.ccap').textContent=c.name}if(!shots[c.id])M.shot(c.id,'cached').then(function(s){setShot(c.id,s)}).catch(function(){})});build();drawBar();drawGone()}
drawThumbs();drawInfo()}).catch(function(e){if(!loaded){loaded=true;err=e.message;build();drawBar()}})}
load().then(function(){if(location.hash==='#add'){history.replaceState(null,'',location.pathname);add()}});
setInterval(function(){if(!document.hidden)load()},8000);setInterval(stamp,30000);
document.addEventListener('visibilitychange',function(){if(document.hidden)stopAll(T('切到后台时已停止，点击继续'))});
window.addEventListener('pagehide',function(){stopAll('')});
})();
