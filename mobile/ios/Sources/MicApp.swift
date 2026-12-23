import SwiftUI
import AVFoundation
import Speech
import UIKit

@main struct StatHopMicApp: App {
    var body: some Scene { WindowGroup { MicView() } }
}

/// Status text is a plain String, which SwiftUI does not look up in Localizable.strings.
func localized(_ english: String) -> String { NSLocalizedString(english, comment: "") }

/// Dictation listens in the language the app is shown in.
private let dictationLanguage = Bundle.main.preferredLocalizations.first == "vi" ? "vi-VN" : "en-US"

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
                    Section("Connect to Windows") {
                        Button("Scan microphone code") { focus = false; scanning = true }
                            .disabled(model.mic != nil)
                        TextField("Microphone link from the PC",text:$model.micLink)
                            .textInputAutocapitalization(.never).autocorrectionDisabled().focused($focus)
                        Button(LocalizedStringKey(model.mic == nil ? "Start PC microphone" : "Stop microphone")) {
                            focus=false
                            if model.mic == nil {model.startMic()} else {model.leave()}
                        }
                        if !model.status.isEmpty {Text(model.status)}
                    }
                }.navigationTitle("Windows microphone (experimental)")
            }.navigationViewStyle(.stack).tabItem {Label("PC microphone",systemImage:"mic")}.tag(0)
            NavigationView {
                Form {
                    Section("Offline dictation") {
                        Button(LocalizedStringKey(model.listening ? "Stop and review" : "Dictate")) {
                            focus=false
                            if model.listening {model.endWords()} else {model.startWords()}
                        }.disabled(model.finishingWords)
                        TextEditor(text:$model.draft).frame(minHeight:108).focused($focus)
                        Button("Copy draft") {
                            UIPasteboard.general.string = model.draft
                            model.status = localized("Draft copied. Paste it in StatHop to edit or send.")
                        }.disabled(model.listening || model.finishingWords || model.draft.trimmingCharacters(in:.whitespacesAndNewlines).isEmpty)
                        if !model.status.isEmpty {Text(model.status)}
                    }
                    Section("Send reviewed text to the PC") {
                        TextField("StatHop text sharing link",text:$model.textLink)
                            .textInputAutocapitalization(.never).autocorrectionDisabled().focused($focus)
                        Button("Send text") {focus=false; model.sendWords()}
                            .disabled(model.listening || model.finishingWords || model.sending ||
                                      model.draft.trimmingCharacters(in:.whitespacesAndNewlines).isEmpty)
                    }
                }.navigationTitle("Text")
            }.navigationViewStyle(.stack).tabItem {Label("Text",systemImage:"text.bubble")}.tag(1)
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
                    else { model.status = localized("Could not open the camera. Check camera access or paste the microphone link.") }
                }
                .navigationTitle("Scan microphone code")
                .navigationBarTitleDisplayMode(.inline)
                .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Close") { scanning = false } } }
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
    private let speech = SFSpeechRecognizer(locale:Locale(identifier:dictationLanguage))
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
        guard let link=MicLink(micLink) else {status=localized("Paste a new microphone link from Windows.");return}
        attempt+=1;let current=attempt
        AVAudioSession.sharedInstance().requestRecordPermission { allowed in
            Task { @MainActor in
                guard current==self.attempt else{return}
                guard allowed else {self.status=localized("Allow microphone access.");return}
                // iOS stops the microphone when the screen locks, so keep it on during a call.
                UIApplication.shared.isIdleTimerDisabled=true
                self.status=localized("Connecting…")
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
                self.status=localized("Microphone streaming on the local network. Keep this app open; the screen stays on.")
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
        status=localized("Connection lost. Reconnecting…")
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
            status=localized("This device does not support offline English dictation.");return
        }
        attempt+=1;let current=attempt
        SFSpeechRecognizer.requestAuthorization { speechAccess in
            AVAudioSession.sharedInstance().requestRecordPermission { micAccess in
                Task { @MainActor in
                    guard current==self.attempt else{return}
                    guard speechAccess == .authorized && micAccess else {self.status=localized("Allow microphone and speech recognition access.");return}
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
            guard format.sampleRate>0,format.channelCount>0 else {stopWords();status=localized("Could not open the microphone.");return}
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
                        self.status=self.draft==self.wordsBefore ? localized("No speech recognized.") : localized("Review the text before sending.")
                    }
                }
            }
            engine.prepare();try engine.start()
            listening=true;status=localized("Listening…")
        } catch { stopWords();status=localized("Could not start offline dictation.") }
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
            self.attempt+=1;self.stopWords();self.status=localized("Review the text before sending.")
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
            status=localized("Check the sharing link or the length of the draft.");return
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
                    status=localized("Text sent to the PC.")
                } else {
                    status=localized("The PC has not confirmed the text. Check the connection and the destination field on the PC.")
                }
            } catch {status=localized("Could not confirm the send. Check the PC before sending again.")}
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
