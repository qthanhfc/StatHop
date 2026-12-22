import SwiftUI
import AVFoundation
import Speech
import UIKit

@main struct StatHopMicApp: App {
    var body: some Scene { WindowGroup { MicView() } }
}

private struct MicView: View {
    @StateObject private var model = MicModel()
    @Environment(\.scenePhase) private var phase
    @FocusState private var focus: Bool
    @State private var tab = 0
    @State private var scanning = false

    var body: some View {
        TabView(selection:$tab) {
            NavigationView {
                Form {
                    Section("Kết nối Windows") {
                        Button("Quét mã Mic") { focus = false; scanning = true }
                            .disabled(model.mic != nil)
                        TextField("Liên kết mic từ PC",text:$model.micLink)
                            .textInputAutocapitalization(.never).autocorrectionDisabled().focused($focus)
                        Button(model.mic == nil ? "Bật mic cho PC" : "Dừng mic") {
                            focus=false
                            if model.mic == nil {model.startMic()} else {model.leave()}
                        }
                        if !model.status.isEmpty {Text(model.status)}
                    }
                }.navigationTitle("Mic cho Windows (thử nghiệm)")
            }.navigationViewStyle(.stack).tabItem {Label("Mic cho PC",systemImage:"mic")}.tag(0)
            NavigationView {
                Form {
                    Section("Đọc tiếng Việt ngoại tuyến") {
                        Button(model.listening ? "Dừng và xem lại" : "Nói") {
                            focus=false
                            if model.listening {model.endWords()} else {model.startWords()}
                        }.disabled(model.finishingWords)
                        TextEditor(text:$model.draft).frame(minHeight:108).focused($focus)
                        Button("Sao chép bản nháp") {
                            UIPasteboard.general.string = model.draft
                            model.status = "Đã sao chép. Dán vào StatHop để sửa hoặc gửi."
                        }.disabled(model.listening || model.finishingWords || model.draft.trimmingCharacters(in:.whitespacesAndNewlines).isEmpty)
                        if !model.status.isEmpty {Text(model.status)}
                    }
                    Section("Gửi chữ đã duyệt sang PC") {
                        TextField("Liên kết chia sẻ văn bản của StatHop",text:$model.textLink)
                            .textInputAutocapitalization(.never).autocorrectionDisabled().focused($focus)
                        Button("Gửi chữ") {focus=false; model.sendWords()}
                            .disabled(model.listening || model.finishingWords || model.sending ||
                                      model.draft.trimmingCharacters(in:.whitespacesAndNewlines).isEmpty)
                    }
                }.navigationTitle("Văn bản")
            }.navigationViewStyle(.stack).tabItem {Label("Văn bản",systemImage:"text.bubble")}.tag(1)
        }
        .onOpenURL { value in
            if value.absoluteString == "svmic://dictate" { tab = 1 }
            else if MicLink(value.absoluteString) != nil { model.micLink = value.absoluteString; tab = 0 }
        }
        .sheet(isPresented: $scanning) {
            NavigationView {
                MicQRScanner { result in
                    scanning = false
                    if let link = result { model.micLink = link }
                    else { model.status = "Không mở được camera. Kiểm tra quyền camera hoặc dán liên kết Mic." }
                }
                .navigationTitle("Quét mã Mic")
                .navigationBarTitleDisplayMode(.inline)
                .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Đóng") { scanning = false } } }
            }.navigationViewStyle(.stack)
        }
        .onChange(of:tab) { _ in focus=false;model.leave() }
        .onChange(of:phase) { now in if now == .background {model.leave()} }
    }
}

@MainActor private final class MicModel: ObservableObject {
    @Published var micLink=""
    @Published var textLink=""
    @Published var draft=""
    @Published var status=""
    @Published private(set) var listening=false
    @Published private(set) var finishingWords=false
    @Published private(set) var sending=false
    @Published private(set) var mic:PhoneMic?
    private let speech = SFSpeechRecognizer(locale:Locale(identifier:"vi-VN"))
    private let engine = AVAudioEngine()
    private var request:SFSpeechAudioBufferRecognitionRequest?
    private var task:SFSpeechRecognitionTask?
    private var tapped=false
    private var wordsBefore=""
    private var attempt=0
    private var micLive=false
    private var resumeUntil:Date?

    func leave() {
        attempt += 1
        mic?.stop();endMic()
        stopWords()
        status=""
    }
    func startMic() {
        guard let link=MicLink(micLink) else {status="Dán liên kết mic mới từ Windows.";return}
        attempt+=1;let current=attempt
        AVAudioSession.sharedInstance().requestRecordPermission { allowed in
            Task { @MainActor in
                guard current==self.attempt else{return}
                guard allowed else {self.status="Hãy cấp quyền micro.";return}
                // iOS stops the microphone when the screen locks, so keep it on during a call.
                UIApplication.shared.isIdleTimerDisabled=true
                self.status="Đang kết nối…"
                self.connect(link,current)
            }
        }
    }
    private func connect(_ link:MicLink,_ current:Int) {
        let mic=PhoneMic(link);self.mic=mic
        mic.start(token:link.token){[weak self,weak mic] event in
            guard let self=self, self.mic === mic, current == self.attempt else{return}
            switch event {
            case .live:
                self.micLive=true
                self.status="Đang truyền mic trong mạng nội bộ. Hãy giữ ứng dụng này mở; màn hình sẽ luôn sáng."
            case .ended(let text):
                self.endMic();self.status=text
            case .dropped(let text):
                self.retry(link,current,text)
            }
        }
    }
    /// Tries the same link again while the PC still accepts it. A link that never worked is not retried.
    private func retry(_ link:MicLink,_ current:Int,_ reason:String) {
        if micLive {micLive=false;resumeUntil=Date().addingTimeInterval(PhoneMic.resumeWindow)}
        guard let until=resumeUntil, Date()<until else {endMic();status=reason;return}
        status="Mất kết nối. Đang nối lại…"
        Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds:1_000_000_000)
            guard let self=self, current == self.attempt else{return}
            self.connect(link,current)
        }
    }
    private func endMic() {
        mic=nil;micLive=false;resumeUntil=nil
        UIApplication.shared.isIdleTimerDisabled=false
    }
    func startWords() {
        guard let speech=speech,speech.supportsOnDeviceRecognition,speech.isAvailable else {
            status="Thiết bị chưa hỗ trợ nhận dạng tiếng Việt ngoại tuyến.";return
        }
        attempt+=1;let current=attempt
        SFSpeechRecognizer.requestAuthorization { speechAccess in
            AVAudioSession.sharedInstance().requestRecordPermission { micAccess in
                Task { @MainActor in
                    guard current==self.attempt else{return}
                    guard speechAccess == .authorized && micAccess else {self.status="Hãy cấp quyền micro và nhận dạng giọng nói.";return}
                    self.recordWords(speech,current)
                }
            }
        }
    }
    private func recordWords(_ speech:SFSpeechRecognizer,_ current:Int) {
        do {
            try AVAudioSession.sharedInstance().setCategory(.record,mode:.measurement)
            try AVAudioSession.sharedInstance().setActive(true)
            let input=engine.inputNode, format=engine.inputNode.outputFormat(forBus:0)
            guard format.sampleRate>0,format.channelCount>0 else {stopWords();status="Không mở được micro.";return}
            let request=SFSpeechAudioBufferRecognitionRequest()
            request.requiresOnDeviceRecognition=true
            request.shouldReportPartialResults=true
            self.request=request;wordsBefore=draft
            input.installTap(onBus:0,bufferSize:1024,format:format){ buffer,_ in request.append(buffer) }
            tapped=true
            task=speech.recognitionTask(with:request){[weak self] result,error in
                let value=result?.bestTranscription.formattedString
                let done=result?.isFinal == true || error != nil
                Task { @MainActor in
                    guard let self=self,self.attempt==current else{return}
                    if let value=value,!value.isEmpty {
                        let prefix=self.wordsBefore.isEmpty ? "" : self.wordsBefore+" "
                        self.draft=String((prefix+value).prefix(2000))
                    }
                    if done {
                        self.attempt+=1;self.stopWords()
                        self.status=self.draft==self.wordsBefore ? "Chưa nhận được chữ." : "Xem lại chữ trước khi gửi."
                    }
                }
            }
            engine.prepare();try engine.start()
            listening=true;status="Đang nghe…"
        } catch { stopWords();status="Không bắt đầu được nhận dạng ngoại tuyến." }
    }
    func endWords() {
        guard listening else{return}
        listening=false;finishingWords=true
        engine.stop()
        if tapped {engine.inputNode.removeTap(onBus:0);tapped=false}
        request?.endAudio()
        let current=attempt
        DispatchQueue.main.asyncAfter(deadline:.now()+4){[weak self] in
            guard let self=self,self.attempt==current else{return}
            self.attempt+=1;self.stopWords();self.status="Xem lại chữ trước khi gửi."
        }
    }
    private func stopWords() {
        let wasActive=request != nil || tapped
        engine.stop()
        if tapped {engine.inputNode.removeTap(onBus:0);tapped=false}
        request?.endAudio();request=nil;task?.cancel();task=nil
        listening=false;finishingWords=false
        if wasActive {try? AVAudioSession.sharedInstance().setActive(false,options:.notifyOthersOnDeactivation)}
    }
    func sendWords() {
        guard let address=TextShareLink(textLink),draft.count<=2000 else {
            status="Kiểm tra lại liên kết chia sẻ hoặc độ dài bản nháp.";return
        }
        let text=draft.trimmingCharacters(in:.whitespacesAndNewlines)
        guard !text.isEmpty,!sending else{return}
        sending=true
        Task {
            defer {sending=false}
            do {
                let result=try await address.send(["text":text])
                if result["result"] == "sent" {
                    if let receipt=result["receipt"],!receipt.isEmpty {
                        _=try? await address.send(["confirm":receipt])
                    }
                    if draft.trimmingCharacters(in:.whitespacesAndNewlines)==text {draft=""}
                    status="Đã gửi chữ sang PC."
                } else {
                    status="PC chưa xác nhận đã nhận chữ. Kiểm tra kết nối và ô nhập trên PC."
                }
            } catch {status="Không xác nhận được lượt gửi. Kiểm tra PC trước khi gửi lại."}
        }
    }
}

private final class NoRedirect: NSObject, URLSessionTaskDelegate {
    func urlSession(_ session: URLSession, task: URLSessionTask, willPerformHTTPRedirection response: HTTPURLResponse,
                    newRequest request: URLRequest, completionHandler: @escaping (URLRequest?) -> Void) { completionHandler(nil) }
}
private struct TextShareLink {
    let url: URL
    let token: String
    init?(_ input:String){
        guard var parts=URLComponents(string:input.trimmingCharacters(in:.whitespacesAndNewlines)),
              let host=parts.host, MicLink.privateIPv4(host),
              parts.scheme=="http" || parts.scheme=="https",
              let port=parts.port, (1...65535).contains(port), parts.path=="/",parts.query==nil,
              parts.user==nil,parts.password==nil,
              let token=parts.percentEncodedFragment, token.range(of:"^svs_[A-Za-z0-9_-]{32}$",options:.regularExpression) != nil else{return nil}
        parts.fragment=nil;parts.path="/api/share"
        guard let url=parts.url else{return nil}
        self.url=url;self.token=token
    }
    func send(_ payload:[String:String]) async throws -> [String:String] {
        let config=URLSessionConfiguration.ephemeral
        config.timeoutIntervalForRequest=12;config.timeoutIntervalForResource=15
        config.connectionProxyDictionary=[:]
        let session=URLSession(configuration:config,delegate:NoRedirect(),delegateQueue:nil)
        defer{session.finishTasksAndInvalidate()}
        var req=URLRequest(url:url);req.httpMethod="POST"
        req.setValue("Bearer "+token,forHTTPHeaderField:"Authorization")
        req.setValue("application/json",forHTTPHeaderField:"Content-Type")
        req.httpBody=try JSONSerialization.data(withJSONObject:payload)
        let (data,response)=try await session.data(for:req)
        guard (response as? HTTPURLResponse)?.statusCode==200,data.count<=8192,
              let result=try JSONSerialization.jsonObject(with:data) as? [String:String] else{throw URLError(.badServerResponse)}
        return result
    }
}
