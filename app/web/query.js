// 接口查询页 /q/<id>：搜索框 + 分类 + 结果。输入和分类写进网址，刷新或收藏都能回来。
(function(){
var M=window.mc,root=document.querySelector('#qr');if(!M||!root)return;
var h=M.h,id=root.dataset.id,box=root.querySelector('form'),inp=box.q,go=box.querySelector('button'),chips=root.querySelector('.qchips'),list=root.querySelector('.qlist'),more=root.querySelector('.qmore'),live=root.querySelector('[role=status]');
var PAGE=40,rows=[],show=[],n=0,group='',ctl=null,text='',tick=0,key='q.'+id;
function recent(v){var l=[];try{l=JSON.parse(M.store(key)||'[]')}catch(e){}if(v===undefined)return l;M.store(key,JSON.stringify(v))}
function remember(q){recent([q].concat(recent().filter(function(x){return x!==q})).slice(0,8))}
// 标题里标出搜的词
function mark(s,ws){var o='',i=0,low=s.toLowerCase();if(low.length!==s.length)return h(s);while(i<s.length){var at=-1,len=0;ws.forEach(function(w){var p=low.indexOf(w,i);if(p>=0&&(at<0||p<at||p===at&&w.length>len)){at=p;len=w.length}});if(at<0)break;o+=h(s.slice(i,at))+'<mark>'+h(s.slice(at,at+len))+'</mark>';i=at+len}return o+h(s.slice(i))}
function words(){return text.toLowerCase().split(/\s+/).filter(Boolean)}
function day(t){var d=new Date(t*1000),n=new Date(),k=Math.round((new Date(n.getFullYear(),n.getMonth(),n.getDate())-new Date(d.getFullYear(),d.getMonth(),d.getDate()))/864e5);return k<=0?T('今天'):k===1?T('昨天##日期'):k<30?T('{0} 天前',k):d.getFullYear()===n.getFullYear()?M.md(t):d.getFullYear()+'-'+M.md(t)}
function row(r,i,ws){var t='<b>'+mark(r.title,ws)+'</b>',meta=[group?'':r.group,r.time?day(r.time):'',r.detail].filter(Boolean).map(h).join(' · ');
return '<li style="--i:'+Math.min(i,11)+'"><div class="qt">'+(r.open?'<a href="'+h(r.link)+'" target="_blank" rel="noopener noreferrer">'+t+'</a>':t)+'<small>'+meta+(r.code?(meta?' · ':'')+'<code>'+h(r.code)+'</code>':'')+'</small></div>'+(r.link?'<button type="button" data-cp="'+rows.indexOf(r)+'">'+M.ic('copy')+T('复制')+'</button>':'')+'</li>'}
function add(first){var ws=words(),part=show.slice(n,n+PAGE);list.insertAdjacentHTML('beforeend',part.map(function(r,i){return row(r,first?i:0,ws)}).join(''));n+=part.length;more.hidden=n>=show.length;if(!more.hidden)more.textContent=T('再显示 {0} 条',Math.min(PAGE,show.length-n))}
function pick(g,first){group=g;show=g?rows.filter(function(r){return r.group===g}):rows;n=0;list.className='qlist '+(first?'in':'swap');void list.offsetWidth;list.innerHTML='';add(first);M.urlSet('g',g);
[].forEach.call(chips.querySelectorAll('button'),function(b){var on=b.dataset.g===g;b.classList.toggle('on',on);b.setAttribute('aria-pressed',on)});thumb(first)}
// 选中的底色滑过去，而不是跳过去
function thumb(jump){var on=chips.querySelector('.on'),t=chips.querySelector('i');if(!on||!t)return;if(jump)t.style.transition='none';t.style.width=on.offsetWidth+'px';t.style.transform='translate('+on.offsetLeft+'px,'+on.offsetTop+'px)';if(jump){void t.offsetWidth;t.style.transition=''}
var l=on.offsetLeft-chips.clientWidth/2+on.offsetWidth/2;if(chips.scrollTo)chips.scrollTo({left:l,behavior:jump?'auto':'smooth'})}
function blank(html){list.className='qlist';list.innerHTML='<li class="qnone">'+html+'</li>';more.hidden=true;chips.hidden=true}
function start(){var l=recent();if(!l.length){list.innerHTML='';list.className='qlist empty';more.hidden=chips.hidden=true;return}
blank('<span>'+T('最近搜过')+'</span><div class="qrec">'+l.map(function(x){return '<button type="button" data-q="'+h(x)+'">'+h(x)+'</button>'}).join('')+'<button type="button" class="link" data-clear>'+T('清除')+'</button></div>')}
function busy(on){clearInterval(tick);root.classList.toggle('busy',on);box.setAttribute('aria-busy',on);go.textContent=on?T('停止'):T('搜索##按钮');if(on){var t0=Date.now();tick=setInterval(function(){var s=Math.round((Date.now()-t0)/1000);if(s>=3)live.textContent=T('已等 {0} 秒',s)},1000)}}
function skel(){var s='';for(var i=0;i<6;i++)s+='<li class="sk"><div class="qt"><u style="width:'+(72-i*13%34)+'%"></u><u style="width:'+(24+i*7%16)+'%"></u></div></li>';list.className='qlist';list.innerHTML=s;more.hidden=true;chips.hidden=true}
function run(q,g){if(ctl)ctl.abort();text=q;inp.value=q;M.urlSet('q',q);if(!q){ctl=null;busy(false);live.textContent='';M.urlSet('g','');return start()}
var me=ctl=new AbortController(),sk=setTimeout(skel,rows.length||list.querySelector('.qnone')?180:0);live.textContent='';root.classList.add('stale');busy(true);
M.getJSON('/api/query',{method:'POST',body:new URLSearchParams({id:id,q:q}),signal:me.signal}).then(function(j){if(me!==ctl)return;if(j.error)throw new Error(j.error);
remember(q);var ws=words();rows=j.rows;
// 标题里词都有的排前面，再按时间从新到旧
rows.forEach(function(r,i){var s=r.title.toLowerCase();r.hit=ws.every(function(w){return s.indexOf(w)>=0})?1:0;r.at=i});rows.sort(function(a,b){return b.hit-a.hit||(b.time||0)-(a.time||0)||a.at-b.at});
var c={},gs;rows.forEach(function(r){if(r.group)c[r.group]=(c[r.group]||0)+1});gs=Object.keys(c).sort(function(a,b){return c[b]-c[a]});
live.textContent=rows.length?(j.cut?T('只取前 {0} 条',rows.length):T('{0} 条结果',rows.length))+' · '+T('{0} 秒',(j.ms/1000).toFixed(1)):'';
if(!rows.length)return blank('<b>'+T('没有找到「{0}」',h(q))+'</b><span>'+T('换个说法，或者少写几个字')+'</span>');
chips.hidden=gs.length<2;chips.innerHTML='<i></i>'+[['',T('全部'),rows.length]].concat(gs.map(function(x){return [x,x,c[x]]})).map(function(x){return '<button type="button" data-g="'+h(x[0])+'">'+h(x[1])+'<b>'+x[2]+'</b></button>'}).join('');
pick(c[g]?g:'',true)}).catch(function(e){if(me!==ctl||e.name==='AbortError')return;rows=[];live.textContent='';blank('<b>'+T('没查成')+'</b><span>'+h(e.message)+'</span><button type="button" data-again>'+T('再试一次')+'</button>')}).then(function(){clearTimeout(sk);if(me!==ctl)return;ctl=null;busy(false);root.classList.remove('stale')})}
function stop(){if(!ctl)return;ctl.abort();ctl=null;busy(false);root.classList.remove('stale');live.textContent=T('已停止');if(list.querySelector('.sk'))rows.length?pick(group,true):start();if(rows.length)chips.hidden=chips.children.length<3}
box.onsubmit=function(e){e.preventDefault();var q=inp.value.trim();if(ctl&&q===text)return stop();run(q,'');if(matchMedia('(pointer:coarse)').matches)inp.blur()};
inp.addEventListener('input',function(){if(ctl)go.textContent=inp.value.trim()===text?T('停止'):T('搜索##按钮')});
inp.addEventListener('search',function(){if(!inp.value)run('','')});
chips.onclick=function(e){var b=e.target.closest('button');if(b&&b.dataset.g!==group)pick(b.dataset.g)};
list.onclick=function(e){var b=e.target.closest('button');if(!b)return;if(b.dataset.q)return run(b.dataset.q,'');if('again' in b.dataset)return run(text,'');if('clear' in b.dataset){recent([]);return start()}
if(b.dataset.cp){var r=rows[+b.dataset.cp];M.copy(r.link+(r.code&&r.link.indexOf(r.code)<0?'\n'+T('提取码：{0}',r.code):''),b)}};
more.onclick=function(){add()};
if(window.IntersectionObserver)new IntersectionObserver(function(l){if(l[0].isIntersecting&&!more.hidden)add()},{rootMargin:'300px'}).observe(more);
window.addEventListener('resize',function(){thumb(true)});
document.addEventListener('keydown',function(e){if(e.key==='/'&&!e.metaKey&&!e.ctrlKey&&!/INPUT|TEXTAREA|SELECT/.test(document.activeElement.tagName)&&!document.querySelector('dialog[open]')){e.preventDefault();inp.focus();inp.select()}});
var q0=M.urlGet('q',/^[\s\S]{1,200}$/)||'',g0=M.urlGet('g',/^[\s\S]{1,60}$/)||'';run(q0,g0);if(!q0&&!matchMedia('(pointer:coarse)').matches)inp.focus();
})();
