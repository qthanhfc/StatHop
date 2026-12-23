import AVFoundation
import CryptoKit
import Network
import Security
import Foundation

struct MicLink {
    let host: String
    let port: UInt16
    let fingerprint: Data
    let token: Data

    static func privateIPv4(_ ip: String) -> Bool {
        let p = ip.split(separator: ".", omittingEmptySubsequences: false)
        let a = p.compactMap { UInt8($0) }
        guard p.count == 4, a.count == 4, zip(p,a).allSatisfy({ String($0.1) == $0.0 }) else { return false }
        return a[0] == 10 || (a[0] == 192 && a[1] == 168) || (a[0] == 172 && (16...31).contains(a[1]))
    }
    private static func hex(_ piece: Substring) -> Data? {
        let chars = Array(piece.utf8)
        guard chars.count == 64, chars.allSatisfy({ (48...57).contains($0) || (97...102).contains($0) }) else { return nil }
        return Data(stride(from:0,to:64,by:2).map { i in
            func nibble(_ v: UInt8) -> UInt8 { v <= 57 ? v - 48 : v - 87 }
            return (nibble(chars[i]) << 4) | nibble(chars[i+1])
        })
    }
    init?(_ input: String) {
        guard let url = URLComponents(string: input.trimmingCharacters(in: .whitespacesAndNewlines)),
              url.scheme == "svmic", let host = url.host, Self.privateIPv4(host),
              let value = url.port, let port = UInt16(exactly:value), port > 0,
              url.user == nil, url.password == nil, url.query == nil, url.fragment == nil else { return nil }
        let paths = url.percentEncodedPath.split(separator:"/", omittingEmptySubsequences:false)
        guard paths.count == 3, paths[0].isEmpty, let pin = Self.hex(paths[1]), let token = Self.hex(paths[2]) else { return nil }
        self.host = host; self.port = port; self.fingerprint = pin; self.token = token
    }
}

enum MicEvent {
    case live
    /// The network or the audio route changed. The same link may still work.
    case dropped(String)
    /// The person or the PC ended the microphone.
    case ended(String)
}

final class PhoneMic {
    /// The PC keeps the link this long after a drop (phonemic.ResumeWindow).
    static let resumeWindow: TimeInterval = 120
    private let connection: NWConnection
    private let network = DispatchQueue(label:"SyncVoice.PhoneMic")
    private let engine = AVAudioEngine()
    private let slots = DispatchSemaphore(value: 6)
    private var installed = false
    private var stopped = false
    private var streaming = false
    private var state: ((MicEvent) -> Void)?
    private var observers: [NSObjectProtocol] = []
    private var timeout: DispatchWorkItem?

    init(_ link: MicLink) {
        let options = NWProtocolTLS.Options()
        let pin = link.fingerprint
        sec_protocol_options_set_min_tls_protocol_version(options.securityProtocolOptions,.TLSv13)
        sec_protocol_options_set_verify_block(options.securityProtocolOptions, { _,secTrust,complete in
            let trust = sec_trust_copy_ref(secTrust).takeRetainedValue()
            guard let chain = SecTrustCopyCertificateChain(trust) as? [SecCertificate], let leaf = chain.first else {complete(false);return}
            complete(Data(SHA256.hash(data: SecCertificateCopyData(leaf) as Data)) == pin)
        },network)
        let params = NWParameters(tls:options,tcp:NWProtocolTCP.Options())
        connection = NWConnection(host:NWEndpoint.Host(link.host),port:NWEndpoint.Port(rawValue:link.port)!,using:params)
    }
    func start(token: Data, state: @escaping (MicEvent) -> Void) {
        self.state=state
        let deadline=DispatchWorkItem { [weak self] in self?.finish(.dropped(localized("Could not connect. Check the Wi-Fi and create a new microphone code."))) }
        timeout=deadline
        DispatchQueue.main.asyncAfter(deadline:.now()+5,execute:deadline)
        connection.stateUpdateHandler = { [weak self] phase in
            guard let self=self else{return}
            switch phase {
            case .ready:
                self.connection.send(content:token,completion:.contentProcessed { [weak self] error in
                    guard let self=self else{return}
                    if error != nil { DispatchQueue.main.async { self.finish(.dropped(localized("Could not send the pairing code."))) };return }
                    self.connection.receive(minimumIncompleteLength:1,maximumLength:1) { [weak self] data,_,_,_ in
                        DispatchQueue.main.async {
                            guard let self=self,!self.stopped else{return}
                            if data == Data([1]) {self.listen();self.capture()}
                            else {self.finish(.dropped(localized("The pairing code is invalid or has expired.")))}
                        }
                    }
                })
            case .failed:
                DispatchQueue.main.async { self.finish(.dropped(localized("The microphone connection was lost."))) }
            default: break
            }
        }
        connection.start(queue:network)
    }
    /// The PC sends 0 when it ends the microphone. Any other end is a lost connection.
    private func listen() {
        connection.receive(minimumIncompleteLength:1,maximumLength:1) { [weak self] data,_,complete,error in
            DispatchQueue.main.async {
                guard let self=self,!self.stopped else{return}
                if data == Data([0]) {self.finish(.ended(localized("The PC stopped the microphone.")))}
                else if complete || error != nil {self.finish(.dropped(localized("The microphone connection was lost.")))}
                else {self.listen()}
            }
        }
    }
    /// A phone call or a headset change stops the engine without an error.
    private func watchAudio() {
        let center=NotificationCenter.default
        observers=[
            center.addObserver(forName:AVAudioSession.interruptionNotification,object:nil,queue:.main) { [weak self] note in
                let kind=note.userInfo?[AVAudioSessionInterruptionTypeKey] as? UInt
                if kind == AVAudioSession.InterruptionType.began.rawValue {self?.finish(.dropped(localized("Another app paused the microphone.")))}
            },
            center.addObserver(forName:.AVAudioEngineConfigurationChange,object:engine,queue:.main) { [weak self] _ in
                guard let self=self,!self.engine.isRunning else{return}
                self.finish(.dropped(localized("The audio device changed.")))
            }
        ]
    }
    private func capture() {
        timeout?.cancel()
        do {
            let session=AVAudioSession.sharedInstance()
            try session.setCategory(.record,mode:.measurement)
            try session.setActive(true)
            let input=engine.inputNode
            let format=input.outputFormat(forBus:0)
            guard format.sampleRate>0,format.channelCount>0,
                  let pcm=AVAudioFormat(commonFormat:.pcmFormatInt16,sampleRate:16000,channels:1,interleaved:false),
                  let convert=AVAudioConverter(from:format,to:pcm) else {finish(.dropped(localized("Could not open the microphone.")));return}
            var waiting=Data()
            var blocked:Date?
            input.installTap(onBus:0,bufferSize:1024,format:format){ [weak self] buffer,_ in
                guard let self=self, let out=AVAudioPCMBuffer(pcmFormat:pcm,
                          frameCapacity:AVAudioFrameCount(ceil(Double(buffer.frameLength)*16000/format.sampleRate))+32) else{return}
                var used=false
                let result=convert.convert(to:out,error:nil){ _,status in
                    if used {status.pointee = .noDataNow;return nil}
                    used=true;status.pointee = .haveData;return buffer
                }
                guard result != .error, let plane=out.int16ChannelData?[0] else{return}
                waiting.append(Data(bytes:plane,count:Int(out.frameLength)*2))
                let count=waiting.count/640*640
                guard count>0 else{return}
                let frames=Data(waiting.prefix(count))
                waiting.removeFirst(count)
                guard self.slots.wait(timeout:.now()) == .success else {
                    // Nothing has left the phone for a while: the network is gone.
                    let since=blocked ?? Date()
                    blocked=since
                    if Date().timeIntervalSince(since)>4 {
                        DispatchQueue.main.async {[weak self] in self?.finish(.dropped(localized("The microphone connection was lost.")))}
                    }
                    return
                }
                blocked=nil
                self.connection.send(content:frames,completion:.contentProcessed{[weak self,slots=self.slots] error in
                    // Always return the slot: iOS crashes when a semaphore in use goes away.
                    slots.signal()
                    guard let self=self else{return}
                    if error != nil {DispatchQueue.main.async {self.finish(.dropped(localized("The microphone connection was lost.")))}}
                })
            }
            installed=true
            engine.prepare();try engine.start()
            streaming=true;watchAudio();state?(.live)
        }catch{finish(.dropped(localized("Could not open the microphone. Check microphone access.")))}
    }
    func stop() { finish(.ended("")) }
    private func finish(_ event:MicEvent) {
        if stopped{return}
        stopped=true
        timeout?.cancel()
        for observer in observers {NotificationCenter.default.removeObserver(observer)}
        observers=[]
        connection.stateUpdateHandler=nil
        // cancel() closes TLS properly, which tells the PC that the person stopped.
        // After forceCancel() the PC keeps the link for a while.
        if case .dropped = event {connection.forceCancel()} else {connection.cancel()}
        engine.stop()
        if installed {engine.inputNode.removeTap(onBus:0)}
        if installed || streaming {try? AVAudioSession.sharedInstance().setActive(false,options:.notifyOthersOnDeactivation)}
        state?(event)
        state=nil
    }
}
