// 流量统计：左边选设备或订阅，右边看哪天用了多少、去了哪。选择写进网址。
(function(){
var M=window.mc,root=document.querySelector('#traf');if(!M||!root)return;
var h=M.h,f={date:M.urlGet('date',/^\d{4}-\d\d-\d\d$/)||'',src:M.urlGet('src',/^.{1,60}$/)||'',sub:M.urlGet('sub',/^.{1,60}$/)||'',group:M.urlGet('group',/^[01]$/)||M.store('traf.group')||'1'},D=null,all=false,n=0,sig='';
function $(s){return root.querySelector(s)}
function today(){var d=new Date();return d.getFullYear()+'-'+M.md(d/1000)}
function put(e,t){if(e.was!==t){e.was=t;e.innerHTML=t}}
function rows(l,k,name){if(!l.length)return '';return '<h3>'+name+'</h3><button type="button" class="tp'+(f[k]?'':' on')+'" data-k="'+k+'" data-v="" aria-pressed="'+!f[k]+'"><span>'+T('全部')+'</span><b>'+h(D.all)+'</b></button>'+l.map(function(a){var on=f[k]===a.key;return '<button type="button" class="tp'+(on?' on':'')+'" data-k="'+k+'" data-v="'+h(a.key)+'" aria-pressed="'+on+'"><span title="'+h(a.key)+'">'+h(a.label)+'</span><b>'+h(a.total)+'</b><i><u style="width:'+a.share+'%"></u></i></button>'}).join('')}
function hosts(l,cls){return l.map(function(a,i){return '<li class="'+(cls||'')+'" style="--i:'+Math.min(i,14)+'"><span title="'+h(a.key)+'">'+h(a.key)+'</span><i><u style="width:'+Math.max(a.pct,1)+'%"></u></i><b>'+h(a.total)+'</b></li>'}).join('')}
function draw(){var dv=D.devs.filter(function(a){return a.key===f.src})[0];
put($('.tpick'),rows(D.devs,'src',T('设备'))+rows(D.subs,'sub',T('订阅')));
var day=D.date===today()?T('今天'):D.date.slice(5),who=[dv?dv.label:f.src,f.sub].filter(Boolean).join(' · ');
put($('.t-hd'),'<div><small>'+h([day,who||T('经代理')].join(' · '))+'</small><b>'+h(D.total).replace(/ (\w+)$/,'<i>$1</i>')+'</b></div><dl><div><dt>'+T('下载')+'</dt><dd>'+h(D.down)+'</dd></div><div><dt>'+T('上传')+'</dt><dd>'+h(D.up)+'</dd></div><div><dt>'+T('连接##次数')+'</dt><dd>'+D.conns+'</dd></div></dl>');
// 柱子留着原来的，只改高度，换筛选时看得出此消彼长
var t=$('.tbars'),days=D.trend.map(function(x){return x.date}).join();if(t.days!==days){t.days=days;t.innerHTML=D.trend.map(function(x){return '<button type="button" data-d="'+x.date+'"><em></em><span><i></i></span><small>'+x.date.slice(5)+'</small></button>'}).join('')}
D.trend.forEach(function(x,i){var b=t.children[i],on=x.date===D.date;b.classList.toggle('on',on);b.setAttribute('aria-pressed',on);b.setAttribute('aria-label',x.date+' '+x.total);b.querySelector('em').textContent=x.total;b.querySelector('i').style.height=Math.max(x.pct,2)+'%'});
if(!t.dataset.at){t.dataset.at=1;var o=t.querySelector('.on');if(o)t.scrollLeft=o.offsetLeft-t.clientWidth+o.offsetWidth+8}
var s=[D.date,f.src,f.sub,f.group].join('|'),l=all?D.hosts:D.hosts.slice(0,12),u=$('.thosts');u.classList.toggle('in',s!==sig);sig=s;put(u,hosts(l)||'<li class="tnone">'+(who?T('这一天它没有走代理'):T('这一天还没有流量'))+'</li>');
var m=$('.tmore');m.hidden=all||D.hosts.length<=12;m.textContent=T('显示全部 {0} 个',D.hosts.length);$('.tcut').hidden=!(all&&D.more);$('.tcut').textContent=T('还有 {0} 个用得很少的没列出来',D.more);
$('.tgroup').checked=f.group==='1';var x=$('.tdirect');x.hidden=!D.directTotal;put(x.querySelector('summary'),T('没走代理的 {0}',h(D.directTotal))+M.ic('chev'));put(x.querySelector('ul'),hosts(D.direct,'dim'))}
function load(){var me=++n;root.classList.add('wait');M.getJSON('/api/traffic?'+new URLSearchParams({date:f.date,src:f.src,sub:f.sub,group:f.group})).then(function(j){if(me!==n)return;D=j;draw()}).catch(function(e){if(me===n)M.note(T('读取失败：{0}',e.message),'bad')}).then(function(){if(me===n)root.classList.remove('wait')})}
function set(k,v){f[k]=v;M.urlSet(k,k==='group'?'':v);all=false;load()}
root.addEventListener('click',function(e){var b=e.target.closest('button');if(!b)return;if(b.dataset.k)set(b.dataset.k,f[b.dataset.k]===b.dataset.v?'':b.dataset.v);else if(b.dataset.d)set('date',b.dataset.d===today()?'':b.dataset.d);else if(b.classList.contains('tmore')){all=true;draw()}});
$('.tgroup').onchange=function(){M.store('traf.group',this.checked?'1':'0');set('group',this.checked?'1':'0')};
$('.tbars').addEventListener('keydown',function(e){var d=e.key==='ArrowLeft'?-1:e.key==='ArrowRight'?1:0,b=d&&document.activeElement.closest('[data-d]'),x=b&&(d<0?b.previousElementSibling:b.nextElementSibling);if(x){e.preventDefault();x.focus();x.click()}});
load();setInterval(function(){if(!document.hidden&&(!f.date||f.date===today()))load()},30000);
})();
