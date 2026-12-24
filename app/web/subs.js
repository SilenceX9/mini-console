// 订阅用量：一眼看还剩多少、什么时候到期；节点、换链接都在原位展开，不跳页。
(function(){
var M=window.mc,root=document.querySelector('#subs');if(!M||!root)return;
var h=M.h,D=null,busy={},open=M.urlGet('n',/^.{1,30}$/)||'',nodes=null,timer=null;
function $(s){return root.querySelector(s)}
function one(n){return D.subs.filter(function(s){return s.name===n})[0]}
function when(s){return s.days<0?T('不限期'):s.days===0?T('今天到期'):T('{0} 天后到期',s.days)}
function card(s){return '<section class="scard '+s.level+(open===s.name?' on':'')+'" data-n="'+h(s.name)+'"><div class="s-hd"><b>'+h(s.label)+'</b><small>'+h(s.mask)+'</small>'+(D.fixed?'':'<span class="sp"></span><button type="button" class="ib d" data-do="del" title="'+T('删除')+'" aria-label="'+T('删除 {0}',h(s.label))+'">'+M.ic('trash')+'</button>')+'</div><div class="s-big"></div><p class="s-sub"></p><div class="meter"><i></i></div><p class="s-use"></p><p class="s-err" hidden></p><div class="s-act"></div></section>'}
function put(e,t){if(e.was!==t){var old=e.was;e.was=t;e.innerHTML=t;if(old!==undefined&&e.classList.contains('s-big')){e.classList.remove('hop');void e.offsetWidth;e.classList.add('hop')}}}
function fill(e,s){var b=busy[s.name]||busy[''],f=function(c){return e.querySelector(c)};e.className='scard '+s.level+(open===s.name?' on':'')+(b?' busy':'');
put(f('.s-big'),s.at?(s.left?h(s.left).replace(/ (\w+)$/,'<i>$1</i>'):T('不限量')):'—');
put(f('.s-sub'),s.at?'<span>'+(s.left?T('剩余，共 {0}',h(s.total)):T('剩余'))+'</span><span class="exp" title="'+(s.expire?h(new Date(s.expire*1000).toLocaleDateString()):'')+'">'+when(s)+'</span>':T('还没拿到用量'));
f('.meter i').style.width=s.at&&s.total?s.pct+'%':'0';f('.meter').title=s.total?T('已用 {0}%',s.pct):'';
put(f('.s-use'),[s.at?T('下载 {0}，上传 {1}',h(s.down),h(s.up)):'',s.today?T('今天 {0}，昨天 {1}',h(s.today),h(s.yday)):'',s.at?T('{0}更新',h(M.age(s.at))):''].filter(Boolean).map(function(x){return '<span>'+x+'</span>'}).join(''));
var er=s.err?T('没拿到新的用量：{0}',s.err):s.fail?s.last:'';f('.s-err').hidden=!er;f('.s-err').textContent=er;
put(f('.s-act'),(s.nodes?'<button type="button" data-do="nodes" aria-expanded="'+(open===s.name)+'">'+T('{0} 个节点',s.alive+'/'+s.nodes)+M.ic('chev')+'</button>':'')+'<button type="button" data-do="link">'+T('换链接')+'</button><span class="sp"></span><button type="button" class="ib" data-do="re" title="'+T('刷新')+'" aria-label="'+T('刷新 {0}',h(s.label))+'"'+(b?' disabled':'')+'>'+M.ic('refresh')+'</button>')}
function draw(){var g=$('.sgrid'),ids=D.subs.map(function(s){return s.name}).join('\n');
if(g.ids!==ids){g.ids=ids;g.innerHTML=D.subs.map(card).join('')||'<div class="snone"><b>'+T('还没有订阅')+'</b><span>'+T('贴上订阅链接，就能看到还剩多少流量、什么时候到期。')+'</span><button type="button" class="p" data-do="add">'+T('添加订阅')+'</button></div>'}
[].forEach.call(g.querySelectorAll('.scard'),function(e){fill(e,one(e.dataset.n))});
var bad=D.subs.filter(function(s){return s.level==='bad'||s.level==='warn'}).length;$('.ssum').textContent=!D.subs.length?'':bad?T('{0} 个快用完或快到期',bad):T('{0} 个都够用',D.subs.length);
$('.sall').hidden=!D.subs.length;$('.sall').disabled=!!busy['']||D.busy;$('.sall').lastChild.textContent=busy['']?T('刷新中…'):D.busy?T('正在刷新节点…'):T('刷新全部');$('.sadd').hidden=D.fixed||!D.subs.length;
var sh=$('.sshare');sh.hidden=!D.share.length;if(!sh.innerHTML&&D.share.length)sh.innerHTML='<h2>'+T('分发地址')+'</h2>'+D.share.map(function(a,i){return '<div class="url"><span class="chip">'+h(a.name)+'</span><code>'+h(a.show)+'</code><button type="button" data-share="'+i+'">'+M.ic('copy')+T('复制')+'</button></div>'}).join('');
drawNodes()}
function drawNodes(){var p=$('.snodes'),s=open&&one(open);p.hidden=!s;if(!s){p.was='';return}var t='<div class="bar"><h2>'+T('{0} 的节点',h(s.label))+'</h2><small>'+T('按延迟排')+'</small><span class="sp"></span><button type="button" class="x" data-do="close" aria-label="'+T('收起')+'">'+M.ic('x')+'</button></div>'+(!nodes?'<p class="mut">'+T('读取中…')+'</p>':'<div class="ngrid">'+nodes.map(function(n){return '<div class="node"><i class="dot '+n.cls+'"></i><span class="nn" title="'+h(n.name)+'">'+h(n.name)+'</span>'+(n.rate?'<span class="chip">'+h(n.rate)+'×</span>':'')+'<span class="ms '+n.cls+'">'+(n.alive&&n.delay?n.delay+' ms':T('连不上'))+'</span></div>'}).join('')+'</div>');if(p.was!==t){p.was=t;p.innerHTML=t}}
function show(n){open=open===n?'':n;nodes=null;M.urlSet('n',open);draw();if(open)loadNodes()}
function loadNodes(){var n=open;M.getJSON('/api/subs/nodes?name='+encodeURIComponent(n)).then(function(j){if(open===n){nodes=j.nodes;drawNodes()}}).catch(function(){if(open===n){nodes=[];drawNodes()}})}
function load(){clearTimeout(timer);return M.getJSON('/api/subs').then(function(j){D=j;draw();if(open&&one(open))loadNodes();timer=setTimeout(function(){if(document.hidden)timer=setTimeout(load,5000);else load()},j.busy?3000:60000)}).catch(function(e){$('.ssum').textContent=T('读取失败：{0}',e.message);timer=setTimeout(load,15000)})}
function send(path,o,key){busy[key]=1;draw();return M.post(path,o).then(function(j){M.note(j.msg,j.ok?'ok':'bad');return j.ok}).catch(function(e){M.note(T('结果未确认（{0}），请刷新页面',e.message),'bad');return false}).then(function(y){delete busy[key];return load().then(function(){return y})})}
function form(title,name,ok,path){var d=M.dialog(title,(name?'':'<label>'+T('名称')+'<input type="text" name="name" maxlength="30" autocomplete="off"></label>')+'<label>'+T('订阅链接')+'<input type="url" name="url" placeholder="https://" autocomplete="off" spellcheck="false"></label><p class="mut">'+T('链接里有密钥，只存在这台 Mac 上。')+'</p>',ok,function(){var u=d.root.querySelector('[name=url]'),n=d.root.querySelector('[name=name]');if(n&&!n.value.trim())return n.focus();if(!/^https?:\/\/\S+$/.test(u.value.trim())){M.note(T('链接要以 http:// 或 https:// 开头'),'bad');return u.focus()}
var b=d.root.querySelector('.yes');b.disabled=true;send(path,{name:name||n.value.trim(),url:u.value.trim()},name||'').then(function(y){if(y)d.close();else b.disabled=false})},'wide')}
root.addEventListener('click',function(e){var b=e.target.closest('button');if(!b||!D)return;if(b.dataset.share)return M.copy(D.share[+b.dataset.share].url,b);var c=b.closest('.scard'),n=c&&c.dataset.n;
switch(b.dataset.do){case 'nodes':show(n);break;case 'close':show(open);break;case 're':send('/subs/refresh',{name:n},n);break;case 'all':send('/subs/refresh',{name:''},'');break;case 'add':form(T('添加订阅'),'',T('添加'),'/subs/add');break;case 'link':form(T('换掉 {0} 的链接',one(n).label),n,T('换成这个'),'/subs/set');break;
case 'del':M.ask(T('删除 {0}？',one(n).label),T('只从这里移除，不影响你的代理软件。'),T('删除'),true).then(function(y){if(y){if(open===n)open='';send('/subs/delete',{name:n},n)}})}});
load();
})();
