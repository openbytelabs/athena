package main

const viewerHTML = `<!doctype html>
<html lang="tr">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1,maximum-scale=1,user-scalable=no">
<title>Athena Ekran</title>
<style>
html,body{margin:0;height:100%;background:#000;overflow:hidden}
#wrap{position:fixed;inset:0;touch-action:none}
#v{width:100%;height:100%;object-fit:contain;background:#000;display:block}
#msg{position:absolute;inset:0;display:flex;align-items:center;justify-content:center;color:#999;font:14px system-ui;pointer-events:none}
</style>
</head>
<body>
<div id="wrap">
<video id="v" autoplay playsinline muted></video>
<div id="msg">Bağlanıyor…</div>
</div>
<script>
(function(){
"use strict";
var params=new URLSearchParams(location.search);
var token=params.get("token")||"";
var parts=location.pathname.split("/").filter(function(p){return p.length>0;});
var deviceId=parts[parts.length-1]||"";
var video=document.getElementById("v");
var msg=document.getElementById("msg");
var wrap=document.getElementById("wrap");
var failed=false;
var connected=false;
var trackStarted=false;
var connState="new";
var pendingIce=[];
function post(ev){try{if(window.webkit&&window.webkit.messageHandlers&&window.webkit.messageHandlers.athenaRTC){window.webkit.messageHandlers.athenaRTC.postMessage({event:ev});}}catch(e){}}
function fail(){if(failed){return;}failed=true;msg.textContent="Bağlantı kurulamadı";post("failed");}
function maybeConnected(){if(trackStarted&&connState==="connected"&&!connected&&!failed){connected=true;clearTimeout(connectTimer);post("connected");}}
var connectTimer=setTimeout(function(){if(!connected){fail();}},10000);
var proto=location.protocol==="https:"?"wss:":"ws:";
var ws=null;
try{ws=new WebSocket(proto+"//"+location.host+"/api/devices/"+encodeURIComponent(deviceId)+"/signal?token="+encodeURIComponent(token));}catch(e){fail();return;}
var pc=new RTCPeerConnection({iceServers:[{urls:["stun:stun.l.google.com:19302"]}]});
var dc=null;
try{dc=pc.createDataChannel("control",{ordered:false});}catch(e){}
function sendCtl(obj){if(dc&&dc.readyState==="open"){if(obj.t==="mouse"&&dc.bufferedAmount>65536){return;}try{dc.send(JSON.stringify(obj));}catch(e){}}}
pc.onicecandidate=function(e){if(e.candidate&&ws&&ws.readyState===1){try{ws.send(JSON.stringify({type:"ice",candidate:e.candidate.candidate,sdpMid:e.candidate.sdpMid,sdpMLineIndex:e.candidate.sdpMLineIndex}));}catch(err){}}};
pc.ontrack=function(e){trackStarted=true;video.srcObject=e.streams[0];var p=video.play();if(p&&p.catch){p.catch(function(){});}msg.style.display="none";maybeConnected();};
pc.onconnectionstatechange=function(){connState=pc.connectionState;if(pc.connectionState==="connected"){maybeConnected();}if(pc.connectionState==="failed"||pc.connectionState==="closed"){fail();}if(pc.connectionState==="disconnected"){setTimeout(function(){if(pc.connectionState==="disconnected"){fail();}},5000);}};
function flushIce(){while(pendingIce.length>0){var m=pendingIce.shift();pc.addIceCandidate({candidate:m.candidate,sdpMid:m.sdpMid,sdpMLineIndex:m.sdpMLineIndex}).catch(function(){});}}
ws.onmessage=function(e){var m=null;try{m=JSON.parse(e.data);}catch(err){return;}if(!m){return;}if(m.type==="sdp"&&m.sdp){pc.setRemoteDescription(m.sdp).then(function(){flushIce();}).catch(function(){fail();});}else if(m.type==="ice"&&m.candidate){if(pc.remoteDescription){pc.addIceCandidate({candidate:m.candidate,sdpMid:m.sdpMid,sdpMLineIndex:m.sdpMLineIndex}).catch(function(){});}else{pendingIce.push(m);}}else if(m.type==="error"||m.type==="closed"){fail();}};
ws.onerror=function(){if(!connected){fail();}};
ws.onclose=function(){if(!connected){fail();}};
ws.onopen=function(){try{pc.addTransceiver("video",{direction:"recvonly"});}catch(e){}pc.createOffer().then(function(o){return pc.setLocalDescription(o);}).then(function(){if(ws.readyState===1){ws.send(JSON.stringify({type:"sdp",sdp:pc.localDescription}));}}).catch(function(){fail();});};
window.addEventListener("pagehide",function(){try{pc.close();}catch(e){}try{ws.close();}catch(e){}});
function normPoint(cx,cy){var r=video.getBoundingClientRect();var vw=video.videoWidth||16;var vh=video.videoHeight||9;var s=Math.min(r.width/vw,r.height/vh);var dw=vw*s;var dh=vh*s;var ox=r.left+(r.width-dw)/2;var oy=r.top+(r.height-dh)/2;if(dw<=0||dh<=0){return{x:0.5,y:0.5};}var x=(cx-ox)/dw;var y=(cy-oy)/dh;if(x<0){x=0;}if(x>1){x=1;}if(y<0){y=0;}if(y>1){y=1;}return{x:x,y:y};}
var pointers=new Map();
var startT=0;
var startX=0;
var startY=0;
var moved=false;
var pinchDist=0;
var scale=1;
function applyScale(){wrap.style.transform="scale("+scale+")";}
wrap.addEventListener("contextmenu",function(e){e.preventDefault();});
wrap.addEventListener("pointerdown",function(e){try{wrap.setPointerCapture(e.pointerId);}catch(err){}pointers.set(e.pointerId,{x:e.clientX,y:e.clientY});if(pointers.size===1){startT=Date.now();startX=e.clientX;startY=e.clientY;moved=false;}if(pointers.size===2){var pts=Array.from(pointers.values());pinchDist=Math.hypot(pts[0].x-pts[1].x,pts[0].y-pts[1].y);moved=true;}});
wrap.addEventListener("pointermove",function(e){if(!pointers.has(e.pointerId)){return;}pointers.set(e.pointerId,{x:e.clientX,y:e.clientY});if(pointers.size===2){var pts=Array.from(pointers.values());var d=Math.hypot(pts[0].x-pts[1].x,pts[0].y-pts[1].y);if(pinchDist>0&&d>0){scale=Math.max(1,Math.min(4,scale*d/pinchDist));applyScale();}pinchDist=d;moved=true;return;}if(pointers.size===1){if(Math.abs(e.clientX-startX)>10||Math.abs(e.clientY-startY)>10){moved=true;}var p=normPoint(e.clientX,e.clientY);sendCtl({t:"mouse",x:p.x,y:p.y});}});
function endPointer(e,isCancel){var wasDown=pointers.has(e.pointerId);pointers.delete(e.pointerId);if(pointers.size===0&&wasDown&&!isCancel&&!moved){var dt=Date.now()-startT;var p=normPoint(e.clientX,e.clientY);if(dt>450){sendCtl({t:"click",button:"right",x:p.x,y:p.y});}else{sendCtl({t:"click",button:"left",x:p.x,y:p.y});}}if(pointers.size===0){moved=false;pinchDist=0;}}
wrap.addEventListener("pointerup",function(e){endPointer(e,false);});
wrap.addEventListener("pointercancel",function(e){endPointer(e,true);});
wrap.addEventListener("dblclick",function(){scale=1;applyScale();});
})();
</script>
</body>
</html>
`
