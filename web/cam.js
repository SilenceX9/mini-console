// 网页里播一路摄像头。
// Chrome/Edge/Firefox 走 WebSocket + MSE：不占 HTTP 长连接，几路一起看也不会把页面请求堵住。
// Safari/iPhone 走 HLS。
(function(){
var CODECS=['avc1.640029','avc1.64002A','avc1.640033','hvc1.1.6.L153.B0','mp4a.40.2','mp4a.40.5','flac','opus'];
function apple(v){return /Apple/.test(navigator.vendor)&&v.canPlayType('application/vnd.apple.mpegurl')}
// o: sub 用子码流；hevc 主码流是 H.265；controls；on(state) state = live / error
window.camPlay=function(box,id,o){
var v=document.createElement('video'),src=encodeURIComponent(id+(o.sub?'_sub':'')),dead=false,ws,ms,url,sb,queue=[],wait;
v.muted=true;v.autoplay=true;v.playsInline=true;v.controls=!!o.controls;box.appendChild(v);
function say(s){if(!dead&&o.on)o.on(s)}
function fail(){if(dead)return;say('error');stop()}
function stop(){if(dead)return;dead=true;clearTimeout(wait);if(ws){ws.onclose=ws.onmessage=ws.onerror=null;ws.close()}v.onerror=v.onplaying=null;v.pause();v.removeAttribute('src');v.load();v.remove();if(url)URL.revokeObjectURL(url);queue=[]}
function start(){var p=v.play();if(p)p.catch(function(){})}
var started=false;v.onplaying=function(){started=true;clearTimeout(wait);say('live')};
wait=setTimeout(fail,45000);
if(apple(v)){var alt=false,load=function(){v.src='/cams/live/stream.m3u8?src='+src+((!o.sub&&o.hevc)!==alt?'&mp4':'');start()};
v.onerror=function(){if(alt)fail();else{alt=true;load()}};load()}
else if(window.MediaSource){ms=new MediaSource();url=URL.createObjectURL(ms);v.src=url;v.onerror=fail;
// 缓冲只留最近一段，落后太多就跳到最新
var pump=function(){if(dead||!sb||sb.updating)return;var b=sb.buffered;
if(b.length){var a=b.start(0),z=b.end(b.length-1);if(v.currentTime<a||!v.paused&&z-v.currentTime>8)v.currentTime=Math.max(a,z-1);if(z-a>30){try{sb.remove(a,z-12)}catch(e){fail()}return}}
if(queue.length){try{sb.appendBuffer(queue.shift())}catch(e){fail()}}if(!started&&v.paused)start()};
ms.addEventListener('sourceopen',function(){if(dead)return;
ws=new WebSocket((location.protocol==='https:'?'wss://':'ws://')+location.host+'/cams/live/ws?src='+src);ws.binaryType='arraybuffer';
ws.onopen=function(){ws.send(JSON.stringify({type:'mse',value:CODECS.filter(function(c){return MediaSource.isTypeSupported('video/mp4; codecs="'+c+'"')}).join()}))};
ws.onmessage=function(e){if(dead)return;if(typeof e.data!=='string'){queue.push(e.data);if(queue.length>300)fail();else pump();return}
var m;try{m=JSON.parse(e.data)}catch(x){return}if(m.type==='mse'&&!sb){try{sb=ms.addSourceBuffer(m.value);sb.mode='segments';sb.addEventListener('updateend',pump)}catch(x){fail()}}else if(m.type==='error')fail()};
ws.onclose=fail},{once:true})}
else{v.src='/cams/live/stream.mp4?src='+src;v.onerror=fail;start()}
return {stop:stop,video:v}};
})();
