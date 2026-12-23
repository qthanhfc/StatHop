"use strict";

const alertCopy = {
  intro:["Cảnh báo trên Windows khi StatHop đang chạy, kể cả thu xuống khay. Không theo dõi khi máy ngủ hoặc app đã thoát.","Windows alerts while StatHop is running, including in the tray. No monitoring while the PC sleeps or the app is closed."],
  new:["Tạo quy tắc","New rule"], rules:["Danh sách quy tắc","Rules"], enabled:["Bật","Enabled"], rule:["Quy tắc","Rule"],
  last:["Lần báo gần nhất","Last alert"], edit:["Sửa","Edit"], emptyRules:["Không có quy tắc trong nhóm này.","No rules in this group."],
  history:["Lịch sử cảnh báo","Alert history"], emptyHistory:["Chưa có sự kiện.","No events yet."],
  name:["Tên quy tắc (không bắt buộc)","Rule name (optional)"], metric:["Chỉ số","Metric"], disk:["Dung lượng đã dùng ổ C:","C: drive used space"],
  vps:["CPU VPS","VPS CPU"], target:["VPS được theo dõi","VPS to monitor"], threshold:["Vượt ngưỡng (%)","Above threshold (%)"],
  hold:["Duy trì (phút)","Sustained for (minutes)"], save:["Lưu quy tắc","Save rule"], test:["Gửi thử","Send test"], remove:["Xóa quy tắc","Delete rule"],
  quiet:["Giờ im lặng","Quiet hours"], quietOn:["Bật giờ im lặng","Enable quiet hours"], from:["Từ","From"], to:["Đến","To"], saveQuiet:["Lưu giờ im lặng","Save quiet hours"],
  quietNote:["Theo giờ máy tính. Sự kiện vẫn được ghi, nhưng không hiện thông báo.","Uses local PC time. Events are logged without a notification."],
  missing:["VPS này chưa sẵn sàng. Thêm hoặc bật trong Nguồn dữ liệu.","This VPS is unavailable. Add or enable it in Data sources."],
  all:["Tất cả","All"], host:["Máy tính","Computer"], active:["Đang vượt ngưỡng","Above threshold"], more:["Xem tất cả","Show all"], less:["Thu gọn","Show less"],
  muted:["Giờ im lặng","Quiet hours"], tested:["Gửi thử","Test"], waits:["Chưa báo","Not yet"],
  problem:["Không đọc hoặc lưu được tệp cảnh báo. Kiểm tra quyền ghi hoặc lưu lại quy tắc.","Could not read or save the alerts file. Check access or save rules again."],
  temperature:["Nhiệt độ CPU","CPU temperature"], quota:["Hạn mức AI đã dùng","AI quota used"], reset:["Xác nhận hạn mức đã reset","Confirmed AI quota reset"],
  unavailable:["Không đọc được dữ liệu VPS","VPS data source unavailable"], service:["Dịch vụ VPS báo dừng","VPS service reported stopped"],
  provider:["Ứng dụng AI","AI provider"], window:["Cửa sổ hạn mức","Quota window"], fiveHours:["5 giờ","5 hours"], week:["Tuần","Week"],
  ai:["AI","AI"], degrees:["Vượt nhiệt độ","Above temperature"], noSample:["Chờ mẫu hợp lệ","Waiting for a valid sample"],
  claudeNote:["Claude dùng dữ liệu Claude Desktop đã lưu, không gửi prompt. Nguồn này không có mốc reset.","Claude uses cached Desktop data without sending prompts. This source does not report reset times."],
  resetNote:["Chỉ báo sau khi nguồn xác nhận chu kỳ mới; không dựa vào đồng hồ đếm ngược.","Alerts only after the source confirms a new quota cycle."],
  confirmed:["Xóa quy tắc này? Lịch sử được giữ lại.","Delete this rule? History will be kept."],
};
let alertUnit="", alertsView, alertSelected="", alertFilter="all", alertAllHistory=false, alertKey="", alertQuietKey="", alertTargetsKey="", alertEditRevision=0;
function alertT(key) { return alertCopy[key]?.[studioLocale().toLowerCase().startsWith("en") ? 1 : 0] || key; }
function alertBtn(label, cls, fn) {
  const b=field("button",label,cls);
  b.type="button"; b.onclick=fn; return b;
}
function alertVPS(kind) {return kind.startsWith("vps-");}
function alertAI(kind) {return kind.startsWith("ai-");}
function alertBinary(kind) {return kind==="vps-unavailable" || kind==="vps-service";}
const alertKindCopy={disk:"disk","vps-cpu":"vps",temperature:"temperature","ai-quota":"quota","ai-reset":"reset","vps-unavailable":"unavailable","vps-service":"service"};
const alertDegrees=celsius=>Number(toDegrees(celsius).toFixed(1));
function alertName(rule) {return rule.Name || alertT(alertKindCopy[rule.Kind]);}
function alertApplyTarget(fallback) {
  if (!alertsView) return;
  const input=byID("alert-target"), targets=alertsView.Targets || [];
  const current=fallback ?? input.value;
  const retained=current && !targets.some(t=>t.Code===current);
  const key=JSON.stringify([targets,retained?current:""]);
  if (alertTargetsKey!==key) {
    alertTargetsKey=key;
    const entries=targets.map(t=>new Option(t.Label,t.Code,false,false));
    if (retained) entries.push(new Option(current,current,false,false));
    input.replaceChildren(...entries);
  }
  if (current && Array.from(input.options).some(o=>o.value===current)) input.value=current;
  const kind=byID("alert-kind").value;
  const vp=alertVPS(kind), ai=alertAI(kind), reset=kind==="ai-reset", binary=alertBinary(kind);
  const provider=byID("alert-provider");
  provider.querySelector('[value="claude"]').disabled=reset;
  if (reset && provider.value==="claude") provider.value="codex";
  byID("alert-provider-label").hidden=!ai;
  byID("alert-window-label").hidden=!ai;
  byID("alert-service-label").hidden=kind!=="vps-service";
  byID("alert-ai-note").hidden=!ai || !reset && provider.value!=="claude";
  byID("alert-ai-note").textContent=alertT(reset?"resetNote":"claudeNote");
  const threshold=byID("alert-threshold"), hold=byID("alert-hold"), temp=kind==="temperature";
  byID("alert-threshold-label").hidden=binary||reset;
  byID("alert-hold-label").hidden=reset;
  threshold.disabled=binary||reset;
  hold.disabled=reset;
  threshold.min=temp?String(Math.ceil(toDegrees(40))):"1";
  threshold.max=temp?String(Math.floor(toDegrees(125))):"99.9";
  hold.min=binary?"1":"0";
  byID("alert-threshold-text").textContent=temp?alertT("degrees")+" ("+studioUnit()+")":alertT("threshold");
  const picked=targets.find(t=>t.Code===input.value);
  byID("alert-target-label").hidden=!vp;
  byID("alert-target-note").hidden=!vp || Boolean(picked && !picked.Disabled);
  byID("alert-save").disabled=vp && (!picked || picked.Disabled && byID("alert-enabled").checked);
}
function alertEditRule(rule) {
  alertSelected=rule?.ID || "";
  byID("alert-edit-heading").textContent=alertT(rule?"edit":"new");
  byID("alert-name").value=rule?.Name || "";
  byID("alert-kind").value=rule?.Kind || "disk";
  byID("alert-threshold").value=rule?.Kind==="temperature"?alertDegrees(rule.Threshold):rule?.Threshold ?? 90;
  byID("alert-hold").value=(rule?.HoldSeconds ?? 0)/60;
  byID("alert-enabled").checked=Boolean(rule?.Enabled);
  byID("alert-provider").value=alertAI(rule?.Kind || "")?rule.Target:"codex";
  byID("alert-window").value=alertAI(rule?.Kind || "")?rule.Metric:"5h";
  byID("alert-service").value=rule?.Kind==="vps-service"?rule.Metric:"nginx";
  byID("alert-test").disabled=!rule;
  byID("alert-delete").disabled=!rule;
  alertApplyTarget(alertVPS(rule?.Kind || "")?rule.Target:"");
}
function renderAlerts(state) {
  if (!state) return;
  const first=!alertsView;
  alertsView=state;
  const rules=state.Rules || [], history=(state.History || []).slice().reverse();
  const locale=studioLocale();
  document.querySelectorAll("[data-alert-copy]").forEach(n=>{n.textContent=alertT(n.dataset.alertCopy);});
  const problem=byID("alert-problem"); problem.hidden=!state.Problem; problem.textContent=state.Problem?alertT("problem"):"";
  const quietKey=JSON.stringify([state.Quiet,state.Start,state.End]);
  if (alertQuietKey!==quietKey) {
    alertQuietKey=quietKey;
    byID("alert-quiet").checked=state.Quiet;
    const format=n=>String(Math.floor(n/60)).padStart(2,"0")+":"+String(n%60).padStart(2,"0");
    byID("alert-start").value=format(state.Start); byID("alert-end").value=format(state.End);
  }
  if (state.EditRevision && state.EditRevision!==alertEditRevision) {
    alertEditRevision=state.EditRevision;
    alertEditRule(rules.find(x=>x.ID===state.EditedID));
  } else if (alertUnit!==studioUnit() || first || alertSelected && !rules.some(x=>x.ID===alertSelected)) alertEditRule(first?rules[0]:rules.find(x=>x.ID===alertSelected));
  else { alertApplyTarget(); byID("alert-edit-heading").textContent=alertT(alertSelected?"edit":"new"); }
  alertUnit=studioUnit();
  const key=JSON.stringify([rules,history,state.Active,state.Targets,state.Available,locale,studioUnit(),studioOptions().hour12,alertFilter,alertAllHistory]);
  if (alertKey===key) return;
  alertKey=key;
  const group=(rule,filter)=>filter==="all" || (filter==="host" ? rule.Kind==="disk" || rule.Kind==="temperature" : filter==="ai"?alertAI(rule.Kind):alertVPS(rule.Kind));
  byID("alert-filters").replaceChildren(...["all","host","ai","vps"].map(k=>{
    const button=alertBtn((k==="vps"?"VPS":alertT(k))+" ("+rules.filter(r=>group(r,k)).length+")","btn",()=>{alertFilter=k;renderAlerts(alertsView);});
    button.setAttribute("aria-pressed",String(k===alertFilter)); return button;
  }));
  const visible=rules.filter(r=>group(r,alertFilter));
  byID("alert-empty").hidden=visible.length>0;
  byID("alert-rules").replaceChildren(...visible.map(r=>{
    const tr=document.createElement("tr");
    const toggle=document.createElement("input"); toggle.type="checkbox";toggle.className="tg";toggle.checked=r.Enabled;
    toggle.setAttribute("aria-label",alertT("enabled")+": "+alertName(r));
    toggle.disabled=!r.Enabled && alertVPS(r.Kind) && !(state.Targets || []).some(t=>t.Code===r.Target && !t.Disabled);
    toggle.onchange=()=>{toggle.checked=r.Enabled;action("alert-toggle",0,"",{Key:r.ID});};
    const last=history.find(x=>x.ID===r.ID && !x.Test);
    const name=field("strong",alertName(r));
    const target=(state.Targets || []).find(t=>t.Code===r.Target);
    const provider={claude:"Claude",codex:"Codex",antigravity:"Antigravity"};
    const context=alertAI(r.Kind)?provider[r.Target]+" · "+alertT(r.Metric==="week"?"week":"fiveHours"):target?.Label;
    const threshold=alertBinary(r.Kind)||r.Kind==="ai-reset"?"":"> "+(r.Kind==="temperature"?alertDegrees(r.Threshold)+studioUnit():r.Threshold+"%");
    const subtitle=field("div",[context,r.Kind==="vps-service"?r.Metric:"",threshold,r.HoldSeconds?String(r.HoldSeconds/60)+" min":"",
      r.Enabled && state.Available && !state.Available[r.ID]?alertT("noSample"):state.Active?.[r.ID]?alertT("active"):""].filter(Boolean).join(" · "),"lbl");
    for (const content of [[toggle],[name,subtitle],[field("span",last?localTime(last.At):alertT("waits"),"lbl")],[alertBtn(alertT("edit"),"more",()=>alertEditRule(r))]]) {
      const td=document.createElement("td");td.append(...content);tr.append(td);
    }
    return tr;
  }));
  byID("alert-history-empty").hidden=history.length>0;
  byID("alert-history-more").hidden=history.length<=6;
  byID("alert-history-more").textContent=alertT(alertAllHistory?"less":"more");
  byID("alert-history").replaceChildren(...history.slice(0,alertAllHistory?100:6).map(e=>{
    const li=document.createElement("li");
    li.append(field("strong",e.Name),field("span",[localTime(e.At),e.Test?alertT("tested"):null,
      e.Detail,e.Value==null?null:e.Kind==="temperature"?toDegrees(Number(e.Value)).toFixed(1)+studioUnit():Number(e.Value).toFixed(1)+"%",e.Quiet?alertT("muted"):null].filter(Boolean).join(" · "),"lbl"));
    return li;
  }));
}
byID("alert-new").onclick=()=>{alertEditRule();byID("alert-name").focus();};
byID("alert-kind").onchange=()=>{
  const k=byID("alert-kind").value;
  byID("alert-hold").value=({"vps-cpu":5,"vps-service":2,"vps-unavailable":2,temperature:1})[k]||0;
  byID("alert-threshold").value=k==="temperature"?alertDegrees(85):k==="ai-quota"?85:90;
  alertApplyTarget();
};
byID("alert-provider").onchange=()=>alertApplyTarget();
byID("alert-enabled").onchange=()=>alertApplyTarget();
byID("alert-target").onchange=()=>alertApplyTarget();
byID("alert-history-more").onclick=()=>{alertAllHistory=!alertAllHistory;renderAlerts(alertsView);};
byID("alert-test").onclick=()=>{if(alertSelected)action("alert-test",0,"",{Key:alertSelected});};
byID("alert-delete").onclick=()=>{if(alertSelected && window.confirm(alertT("confirmed")))action("alert-delete",0,"",{Key:alertSelected});};
byID("alert-rule-form").onsubmit=e=>{
  e.preventDefault();
  const k=byID("alert-kind").value;
  action("alert-save",0,"",{Key:alertSelected,Alert:{Rule:{Name:byID("alert-name").value,Kind:k,
    Target:k==="disk"?"C:":k==="temperature"?"cpu":alertAI(k)?byID("alert-provider").value:byID("alert-target").value,
    Metric:alertAI(k)?byID("alert-window").value:k==="vps-service"?byID("alert-service").value:"",
    Threshold:alertBinary(k)||k==="ai-reset"?0:k==="temperature"?Number(fromDegrees(Number(byID("alert-threshold").value)).toFixed(4)):Number(byID("alert-threshold").value),
    HoldSeconds:k==="ai-reset"?0:Number(byID("alert-hold").value)*60,Enabled:byID("alert-enabled").checked}}});
};
byID("alert-quiet-form").onsubmit=e=>{
  e.preventDefault();
  const minutes=value=>{const [h,m]=value.split(":").map(Number);return h*60+m;};
  action("alert-quiet",0,"",{Alert:{Quiet:byID("alert-quiet").checked,Start:minutes(byID("alert-start").value),End:minutes(byID("alert-end").value)}});
};