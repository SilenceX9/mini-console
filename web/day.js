// 首页时间轴：拖到哪，芯片、读数、谁在用、服务状态就回到那一刻。数据一次取回（/api/day），拖动时不再请求。
(function(){
var M=window.mc,L=window.mcLive,box=document.getElementById('day');if(!M||!L||!box)return;
function $(s){return box.querySelector(s)}
var h=M.h,rail=$('.drail'),cv=$('canvas'),strip=$('.dstrip'),late=$('.dlate'),cur=$('.dcur'),tag=$('.dcur em'),back=$('#dayback'),ax=$('.xax');
var still=matchMedia('(prefers-reduced-motion:reduce)').matches,day=null,rows=[],got=0,at=0,dev='',drag=false,anim=0,reqN=0,queued=0,wantAt=0;
function end(){return day?day.now+(Date.now()-got)/1000:Date.now()/1000}
function span(){return day?day.span:86400}
function frac(t){return Math.min(Math.max(1-(end()-t)/span(),0),1)}
// 最后一格不晚于 t 的；隔太久说明当时没在记录
function pick(l,t,far){var lo=0,hi=l.length-1,k=-1;while(lo<=hi){var m=lo+hi>>1;if(l[m].t<=t){k=m;lo=m+1}else hi=m-1}return k>=0&&t-l[k].t<=far?l[k]:null}
function downsAt(t){return day.downs.filter(function(d){return d.start<=t&&(!d.end||d.end>t)})}
function near(t){return day.restarts.filter(function(r){return Math.abs(r.t-t)<=300})[0]}
function moment(t){var r=pick(rows,t,day.step*2.5),w=pick(day.who,t,day.whoStep*2);return {t:t,row:r&&r.a,rows:rows,step:day.step,who:w,downs:downsAt(t),restart:near(t)}}
function place(){var f=at?frac(at):1;cur.style.left=f*100+'%';late.style.left=f*100+'%';box.classList.toggle('past',!!at);cur.classList.toggle('flip',f>.5);tag.textContent=at?M.hm(at):'现在';
rail.setAttribute('aria-valuenow',Math.round(f*1440));rail.setAttribute('aria-valuetext',at?M.when(at):'现在')}
function show(){queued=0;var t=wantAt;if(t&&(!day||end()-t<90))t=0;if(t&&day)t=Math.max(t,end()-span());var was=at;at=t;place();if(!was&&!t)return;var m=t?moment(t):null;L.past(m);M.past(m)}
function set(t){wantAt=t;if(!queued)queued=requestAnimationFrame(show)}
// 点一下、按键、回到现在：光标滑过去，沿途的读数一起放过去；拖动时不加任何延迟
function glide(to,ms){cancelAnimationFrame(anim);var stop=to||end(),from=at||end(),t0=performance.now();if(still||document.hidden||Math.abs(stop-from)<60)return set(to);
(function step(n){var k=Math.min(Math.max((n-t0)/ms,0),1),e=1-Math.pow(1-k,3);if(k<1){set(from+(stop-from)*e);anim=requestAnimationFrame(step)}else set(to)})(t0)}
function draw(){if(!day)return;var t1=end(),t0=t1-span();
window.mcPlot(cv,rows,{t0:t0,t1:t1,min:0,max:100,step:day.step,area:true,s:[[0,L.HUE.cpu],[1,L.HUE.gpu]],thin:true});window.mcAxis(ax,t0,t1,'24h');
strip.innerHTML=day.downs.map(function(d){var a=frac(d.start),b=d.end?frac(d.end):1;return '<i class="dn" style="left:'+a*100+'%;width:'+(b-a)*100+'%" title="'+h(d.name+' 中断')+'"></i>'}).join('')+day.restarts.map(function(r){return '<i class="rs" style="left:'+frac(r.t)*100+'%" title="'+h('重启 '+r.name+' '+M.hm(r.t))+'"></i>'}).join('');place()}
function load(){var n=++reqN;M.getJSON('/api/day'+(dev?'?dev='+encodeURIComponent(dev):'')).then(function(j){if(n!==reqN)return;day=j;got=Date.now();rows=j.rows.map(function(r){return {t:r[0],a:r.slice(1)}});box.classList.remove('off');draw();M.day(j);if(at)set(at)}).catch(function(){if(n===reqN&&!day)box.classList.add('off')})}
// 靠近中断的起止时吸过去，短的中断也点得中
function snap(t,px){if(!day)return t;var best=px,out=t,w=rail.clientWidth||1;day.downs.forEach(function(d){[d.start+30,d.end&&d.end-30].forEach(function(x){if(!x)return;var g=Math.abs(x-t)/span()*w;if(g<best){best=g;out=d.end?Math.min(x,(d.start+d.end)/2+Math.max((d.end-d.start)/2-1,0)):x}})});return out}
function timeAt(e){var r=rail.getBoundingClientRect(),f=(e.clientX-r.left)/r.width;return f>1-7/r.width?0:snap(end()-(1-Math.max(f,0))*span(),7)}
var downX=0,moved=false;
rail.addEventListener('pointerdown',function(e){if(e.button||!day)return;drag=true;moved=false;downX=e.clientX;rail.setPointerCapture(e.pointerId);cancelAnimationFrame(anim)});
rail.addEventListener('pointermove',function(e){if(!drag)return;if(!moved&&Math.abs(e.clientX-downX)<4)return;moved=true;box.classList.add('drag');set(timeAt(e))});
rail.addEventListener('pointerup',function(e){if(!drag)return;drag=false;box.classList.remove('drag');if(!moved)glide(timeAt(e),380)});
rail.addEventListener('pointercancel',function(){drag=false;box.classList.remove('drag')});
rail.addEventListener('keydown',function(e){if(!day)return;var s=e.shiftKey?3600:600,b=at||end(),t;if(e.key==='ArrowLeft'||e.key==='ArrowDown')t=b-s;else if(e.key==='ArrowRight'||e.key==='ArrowUp')t=b+s;else if(e.key==='Home')t=end()-span()+60;else if(e.key==='End'||e.key==='Escape')t=0;else return;e.preventDefault();e.stopPropagation();cancelAnimationFrame(anim);set(t&&t<end()-90?t:0)});
back.onclick=function(){glide(0,700);rail.focus({preventScroll:true})};
new ResizeObserver(draw).observe(cv);
setInterval(function(){if(!document.hidden&&!drag){if(Date.now()-got>120000)load();else draw()}},30000);
document.addEventListener('visibilitychange',function(){if(!document.hidden&&Date.now()-got>120000)load()});
window.mcDay={at:function(){return at},go:function(t){if(day)glide(t,480)},reload:load,dev:function(id){if(id===dev&&day)return;dev=id;load()}};
load();
})();
