"use strict";

let targets = null, fileKey = "", fileKind = "all", rowSignature = "", detailSignature = "";
let lastTargets = "";
const eligible = () => devices.filter(p => p.Online && p.CanReceive);
const targetIDs = () => eligible().filter(p => targets?.has(p.ID)).map(p => p.ID);
function clearTargets() {
  targets = null;
  fileKey = lastTargets = "";
}
function resetTargets() {
  const current = Number(byID("picked").value);
  targets = new Set(eligible().filter(p=>p.ID === current).map(p=>p.ID));
  renderTransfers(desktopData);
}
function chooseTargets() {
  const list = byID("recipient-list");
  list.replaceChildren(...devices.map(phone => {
    const label = field("label","","ck");
    const check = document.createElement("input");
    check.type = "checkbox";
    check.value = String(phone.ID);
    check.disabled = !phone.Online || !phone.CanReceive;
    check.checked = !check.disabled && targets?.has(phone.ID);
    const hint = !phone.Online ? studioText("Ngoại tuyến") : !phone.CanReceive ? studioText("Thiếu quyền nhận tệp") : "";
    label.append(check,field("span",phone.Name),field("span",hint,"lbl"));
    return label;
  }));
  if (!devices.length) list.append(field("p",studioText("Ghép điện thoại trong mục Thiết bị để gửi tệp."),"lbl"));
}
document.getElementById("confirm-targets").onclick = () => {
  targets = new Set([...byID("recipient-list").querySelectorAll("input:checked:enabled")].map(x => Number(x.value)));
  byID("desk-dialog").close();
  renderTransfers(desktopData);
};

function sendFiles(kind, files) {
  const Recipients = targetIDs();
  if (desktopData.Sending) return;
  if (!Recipients.length || Recipients.length !== targets.size) {
    showTool("targets");
    return;
  }
  action(kind,0,"",{Recipients,Key:fileKey},files);
}
document.getElementById("pick-files").onclick = () => sendFiles("pick");
const dropArea = document.getElementById("send-area");
document.addEventListener("dragover",event => {
  event.preventDefault();
  const accepts = activePage==="inbox" && dropArea.contains(event.target) && !byID("pick-files").disabled;
  event.dataTransfer.dropEffect = accepts ? "copy" : "none";
  dropArea.classList.toggle("drag", accepts);
});
dropArea.addEventListener("dragleave",event => {if (!dropArea.contains(event.relatedTarget)) dropArea.classList.remove("drag");});
document.addEventListener("drop",event => {
  event.preventDefault();
  dropArea.classList.remove("drag");
  if (activePage!=="inbox" || !dropArea.contains(event.target) || !event.isTrusted) return;
  const files = Array.from(event.dataTransfer.files);
  if (!files.length || files.length>20) return showFeedback(studioText("Chỉ thả từ 1 đến 20 tệp mỗi lượt."));
  if (!webview.postMessageWithAdditionalObjects) return showFeedback(studioText("Hãy dùng Chọn tệp trên phiên bản WebView2 này."));
  try {sendFiles("drop", files);} catch {showFeedback(studioText("Không đọc được tệp vừa thả. Hãy dùng Chọn tệp."));}
});
function isImage(file) { return /\.(?:jpe?g|png|webp|gif|bmp|avif|heic|tiff?)$/i.test(file.Name); }
function fileIcon(file) {
  const type = isImage(file) ? "IMG" : /\.pdf$/i.test(file.Name) ? "PDF" : "FILE";
  return field("span", type, "file-icon "+type.toLowerCase());
}
function pickRow(file) {
  fileKey=file.Key;
  for (const el of byID("file-list").children) el.setAttribute("aria-pressed",String(el.dataset.key===fileKey));
  renderDetail(file);
}
function createRow(file) {
  const row = field("div","","transfer");
  row.dataset.key = file.Key;
  row.classList.toggle("sent",!!file.Sent);
  row.setAttribute("role","button");
  row.tabIndex=0;
  row.onclick=()=>pickRow(file);
  row.onkeydown = event => {
    if (event.target===row && (event.key==="Enter" || event.key===" ")) {event.preventDefault();pickRow(file);}
  };
  const desc = field("span","","description");
  const subtitle = [file.Size,file.Sent ? file.Status : file.From].filter(Boolean).join(" · ");
  desc.append(field("strong",file.Name),field("span",subtitle,"lbl"));
  desc.title = file.Name+"\n"+subtitle;
  const direction=field("span",file.Sent?studioText("↓ xuống điện thoại"):studioText("↑ từ điện thoại"),"chip");
  const time = field("time",new Date(file.When).toLocaleTimeString(studioLocale(),studioHour({hour:"2-digit",minute:"2-digit"})),"mono lbl");
  time.title=localTime(file.When);
  const quick=field("button", file.Sent ? studioText("Gửi lại") : isImage(file) ? studioText("Thư mục") : studioText("Mở"), "btn");
  quick.disabled = file.Sent && byID("pick-files").disabled;
  quick.onclick = event=>{
    event.stopPropagation();
    pickRow(file);
    if (file.Sent) sendFiles("resend");
    else action(isImage(file)?"locate":"open-file",0,"",{Key:file.Key});
  };
  row.append(fileIcon(file),desc,direction,time,quick);
  return row;
}
function renderDetail(file) {
  const detail = byID("file-detail");
  const key = JSON.stringify([file,!!desktopData.English,desktopData.Copying,byID("pick-files").disabled]);
  if (key===detailSignature) return;
  detailSignature=key;
  byID("file-title").textContent = file?.Name || studioText("Chi tiết");
  byID("file-subtitle").textContent = file ? [file.Size,file.Sent?studioText("Đã gửi"):studioText("Đã nhận"),localTime(file.When)].join(" · ") : studioText("Chưa chọn tệp");
  const cover=byID("file-cover"), lines=byID("file-receipts");
  cover.replaceChildren();
  lines.replaceChildren();
  if (file) {
    cover.append(fileIcon(file));
    if (!file.Sent) {
      const save=field("button",studioText("Lưu thành…"),"btn");
      save.disabled=!!desktopData.Copying;
      save.onclick=()=>action("save-copy",0,"",{Key:file.Key});
      cover.append(save);
    }
    if (file.Receipts?.length) {
      for (const receipt of file.Receipts) {
        const line = field("div","","receipt");
        line.append(field("strong",receipt.Name),field("div",receipt.Label,"lbl"));
        if (["queued","visible"].includes(receipt.State)) {
          const cancel=field("button",studioText("Thu hồi tệp"),"more");
          cancel.onclick=()=>action("revoke",receipt.ID,"",{Key:file.Key});
          line.append(cancel);
        }
        lines.append(line);
      }
    } else lines.textContent = file.Sent ? file.Status : studioText("Đã nhận từ ")+(file.From || studioText("điện thoại"));
  } else lines.textContent = studioText("Chọn tệp trong danh sách để xem chi tiết.");
  for (const button of detail.querySelectorAll("[data-file]")) {
    const cmd = button.dataset.file;
    button.disabled = !file || cmd==="resend" && byID("pick-files").disabled || cmd==="copy-file" && !!desktopData.Copying;
    button.onclick=()=>cmd==="resend" ? sendFiles(cmd) : action(cmd,0,"",{Key:file.Key});
  }
}
function renderTransfers(data) {
  if (!data.Phones) return;
  const current = Number(byID("picked").value);
  const phones = eligible();
  if (!targets && phones.some(p=>p.ID===current)) targets = new Set([current]);
  const selected = phones.filter(p=>targets?.has(p.ID));
  const invalid = !selected.length || selected.length!==targets?.size;
  byID("pick-files").disabled = invalid || !!data.Sending;
  const to = byID("send-to");
  to.textContent = !phones.length ? studioText("Chưa có máy trực tuyến được phép nhận tệp") : invalid ? studioText("Chọn lại điện thoại nhận tệp") : studioText("Gửi xuống ")+selected.map(p=>p.Name).join(", ")+" ▾";
  to.title = to.textContent;
  const targetKey = JSON.stringify(devices.map(d=>[d.ID,d.CanReceive,d.Online,d.Name]));
  if (targetKey !== lastTargets && tool==="targets") chooseTargets();
  lastTargets=targetKey;
  if (activePage!=="inbox") return;
  const files=data.Files || [];
  const search=byID("file-search").value.trim().toLowerCase();
  const key=JSON.stringify([studioEnglish,search,fileKind,files,byID("pick-files").disabled]);
  const matches=(file,kind)=>kind==="all" || isImage(file)===(kind==="image");
  const found=files.filter(file=>file.Name.toLowerCase().includes(search));
  const rows=found.filter(file=>matches(file,fileKind));
  if (key!==rowSignature) {
    rowSignature=key;
    for (const el of document.querySelectorAll("[data-kind]")) {
      el.setAttribute("aria-pressed",String(el.dataset.kind===fileKind));
      el.querySelector("span").textContent=found.filter(file=>matches(file,el.dataset.kind)).length;
    }
    const list=byID("file-list");
    const oldScroll=list.scrollTop;
    list.replaceChildren(...rows.map(createRow));
    if (!rows.length) list.append(field("p",files.length?studioText("Không tìm thấy tệp phù hợp."):studioText("Chưa có tệp gửi hoặc nhận."),"empty-note"));
    list.scrollTop=oldScroll;
  }
  const choice=rows.find(f=>f.Key===fileKey) || rows[0];
  if (choice) pickRow(choice);
  else renderDetail(null);
}
for (const el of document.querySelectorAll("[data-kind]")) el.onclick=()=>{fileKind=el.dataset.kind;renderTransfers(desktopData);};
document.getElementById("file-search").oninput=()=>renderTransfers(desktopData);
