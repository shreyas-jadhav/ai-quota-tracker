import AppKit
import Combine
import Foundation
@preconcurrency import UserNotifications

enum AvailabilityStatus: String, Codable {
    case available = "AVAILABLE"
    case exhausted = "EXHAUSTED"
    case notLoggedIn = "NOT_LOGGED_IN"
}

struct QuotaWindow: Codable, Hashable {
    let label: String
    let windowSec: Int64?
    let remainingPct: Double?
    let resetsInText: String?

    enum CodingKeys: String, CodingKey {
        case label
        case windowSec = "window_sec"
        case remainingPct = "remaining_pct"
        case resetsInText = "resets_in_text"
    }
}

struct ModelQuota: Codable, Hashable, Identifiable {
    var id: String { "\(agentID):\(modelID)" }
    let agentID: String
    let agentName: String
    let binary: String
    let modelID: String
    let displayName: String
    let familyKey: String?
    let familyName: String?
    let priority: Int?
    let status: AvailabilityStatus
    let remainingPct: Double?
    let windows: [QuotaWindow]
    let burnRatePctPerHr: Double?
    let source: String?
    let probeNote: String?
    let launchCommand: [String]
    let loginCommand: [String]

    enum CodingKeys: String, CodingKey {
        case agentID = "agent_id"
        case agentName = "agent_name"
        case binary
        case modelID = "model_id"
        case displayName = "display_name"
        case familyKey = "family_key"
        case familyName = "family_name"
        case priority
        case status
        case remainingPct = "remaining_pct"
        case windows
        case burnRatePctPerHr = "burn_rate_pct_per_hr"
        case source
        case probeNote = "probe_note"
        case launchCommand = "launch_command"
        case loginCommand = "login_command"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        agentID = try c.decode(String.self, forKey: .agentID)
        agentName = try c.decode(String.self, forKey: .agentName)
        binary = (try? c.decode(String.self, forKey: .binary)) ?? ""
        modelID = try c.decode(String.self, forKey: .modelID)
        displayName = try c.decode(String.self, forKey: .displayName)
        familyKey = try? c.decode(String.self, forKey: .familyKey)
        familyName = try? c.decode(String.self, forKey: .familyName)
        priority = try? c.decode(Int.self, forKey: .priority)
        status = (try? c.decode(AvailabilityStatus.self, forKey: .status)) ?? .notLoggedIn
        remainingPct = try? c.decode(Double.self, forKey: .remainingPct)
        windows = (try? c.decode([QuotaWindow].self, forKey: .windows)) ?? []
        burnRatePctPerHr = try? c.decode(Double.self, forKey: .burnRatePctPerHr)
        source = try? c.decode(String.self, forKey: .source)
        probeNote = try? c.decode(String.self, forKey: .probeNote)
        launchCommand = (try? c.decode([String].self, forKey: .launchCommand)) ?? []
        loginCommand = (try? c.decode([String].self, forKey: .loginCommand)) ?? []
    }
}

struct AgentSnapshot: Codable, Identifiable {
    var id: String { agentID }
    let agentID: String
    let agentName: String
    let binary: String
    let installed: Bool
    let status: AvailabilityStatus
    let account: String?
    let source: String?
    let windows: [QuotaWindow]
    let models: [ModelQuota]
    let launchCommand: [String]
    let loginCommand: [String]

    enum CodingKeys: String, CodingKey {
        case agentID = "agent_id"
        case agentName = "agent_name"
        case binary
        case installed
        case status
        case account
        case source
        case windows
        case models
        case launchCommand = "launch_command"
        case loginCommand = "login_command"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        agentID = try c.decode(String.self, forKey: .agentID)
        agentName = try c.decode(String.self, forKey: .agentName)
        binary = (try? c.decode(String.self, forKey: .binary)) ?? ""
        installed = (try? c.decode(Bool.self, forKey: .installed)) ?? false
        status = (try? c.decode(AvailabilityStatus.self, forKey: .status)) ?? .notLoggedIn
        account = try? c.decode(String.self, forKey: .account)
        source = try? c.decode(String.self, forKey: .source)
        windows = (try? c.decode([QuotaWindow].self, forKey: .windows)) ?? []
        models = (try? c.decode([ModelQuota].self, forKey: .models)) ?? []
        launchCommand = (try? c.decode([String].self, forKey: .launchCommand)) ?? []
        loginCommand = (try? c.decode([String].self, forKey: .loginCommand)) ?? []
    }
}

struct PriorityModelGroup: Codable, Identifiable {
    var id: String { key }
    let key: String
    let displayName: String
    let benchmarkNote: String?
    let priority: Int
    let status: AvailabilityStatus
    let bestProvider: ModelQuota?
    let providers: [ModelQuota]

    enum CodingKeys: String, CodingKey {
        case key
        case displayName = "display_name"
        case benchmarkNote = "benchmark_note"
        case priority
        case status
        case bestProvider = "best_provider"
        case providers
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        key = try c.decode(String.self, forKey: .key)
        displayName = try c.decode(String.self, forKey: .displayName)
        benchmarkNote = try? c.decode(String.self, forKey: .benchmarkNote)
        priority = (try? c.decode(Int.self, forKey: .priority)) ?? 0
        status = (try? c.decode(AvailabilityStatus.self, forKey: .status)) ?? .notLoggedIn
        bestProvider = try? c.decode(ModelQuota.self, forKey: .bestProvider)
        providers = (try? c.decode([ModelQuota].self, forKey: .providers)) ?? []
    }
}

struct Tip: Codable, Identifiable {
    let id: String
    let action: String
    let toolID: String
    let toolName: String
    let badge: String
    let headline: String
    let detail: String
    let command: String
    let unlocksModels: [String]
    let noLoginFree: Bool

    enum CodingKeys: String, CodingKey {
        case id
        case action
        case toolID = "tool_id"
        case toolName = "tool_name"
        case badge
        case headline
        case detail
        case command
        case unlocksModels = "unlocks_models"
        case noLoginFree = "no_login_free"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        action = (try? c.decode(String.self, forKey: .action)) ?? ""
        toolID = (try? c.decode(String.self, forKey: .toolID)) ?? ""
        toolName = (try? c.decode(String.self, forKey: .toolName)) ?? ""
        badge = (try? c.decode(String.self, forKey: .badge)) ?? ""
        headline = (try? c.decode(String.self, forKey: .headline)) ?? ""
        detail = (try? c.decode(String.self, forKey: .detail)) ?? ""
        command = (try? c.decode(String.self, forKey: .command)) ?? ""
        unlocksModels = (try? c.decode([String].self, forKey: .unlocksModels)) ?? []
        noLoginFree = (try? c.decode(Bool.self, forKey: .noLoginFree)) ?? false
    }
}

struct DashboardSnapshot: Codable {
    let generatedAt: String
    let pollIntervalSec: Int
    let recommended: ModelQuota?
    let recommendedPriority: Int?
    let priorityModels: [PriorityModelGroup]
    let agents: [AgentSnapshot]
    let tips: [Tip]
    let recentAlerts: [AlertEvent]

    enum CodingKeys: String, CodingKey {
        case generatedAt = "generated_at"
        case pollIntervalSec = "poll_interval_sec"
        case recommended
        case recommendedPriority = "recommended_priority"
        case priorityModels = "priority_models"
        case agents
        case tips
        case recentAlerts = "recent_alerts"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        generatedAt = (try? c.decode(String.self, forKey: .generatedAt)) ?? ""
        pollIntervalSec = (try? c.decode(Int.self, forKey: .pollIntervalSec)) ?? 300
        recommended = try? c.decode(ModelQuota.self, forKey: .recommended)
        recommendedPriority = try? c.decode(Int.self, forKey: .recommendedPriority)
        priorityModels = (try? c.decode([PriorityModelGroup].self, forKey: .priorityModels)) ?? []
        agents = (try? c.decode([AgentSnapshot].self, forKey: .agents)) ?? []
        tips = (try? c.decode([Tip].self, forKey: .tips)) ?? []
        recentAlerts = (try? c.decode([AlertEvent].self, forKey: .recentAlerts)) ?? []
    }
}

struct AlertEvent: Codable, Identifiable {
    let id: String
    let title: String
    let message: String
    let timestamp: String?
}

@MainActor
final class QuotaStore: ObservableObject {
    @Published var snapshot: DashboardSnapshot?
    @Published var isBusy: Bool = false
    @Published var toastMessage: String?
    @Published var daemonConnected: Bool = false
    @Published var hasPingConsent = false
    @Published var latestAlert: AlertEvent?

    let baseURL: String
    private var sseTask: Task<Void, Never>?
    private var notifiedAlertIDs = Set<String>()
    private var lastDaemonStartAttempt: Date = .distantPast

    init() {
        self.baseURL = ProcessInfo.processInfo.environment["AIQ_DAEMON_URL"] ?? "http://127.0.0.1:7420"
        hasPingConsent = readPingConsent()
        if hasPingConsent { start() }
    }

    private func consentURL() -> URL {
        FileManager.default.homeDirectoryForCurrentUser.appendingPathComponent(".config/aiq/consent.json")
    }

    private func readPingConsent() -> Bool {
        guard let data = try? Data(contentsOf: consentURL()),
              let object = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else { return false }
        return object["ping_test_agreed"] as? Bool == true
    }

    func agreeAndStart() {
        let url = consentURL()
        do {
            try FileManager.default.createDirectory(at: url.deletingLastPathComponent(), withIntermediateDirectories: true)
            let record: [String: Any] = ["ping_test_agreed": true, "agreed_at": ISO8601DateFormatter().string(from: Date())]
            try JSONSerialization.data(withJSONObject: record, options: [.prettyPrinted]).write(to: url, options: .atomic)
            try? FileManager.default.setAttributes([.posixPermissions: 0o600], ofItemAtPath: url.path)
            hasPingConsent = true
            start()
        } catch {
            showToast("Could not save consent")
        }
    }

    func declineAndQuit() { NSApplication.shared.terminate(nil) }

    var menuBarLabel: String {
        guard hasPingConsent else { return "AI Quota · Setup" }
        guard daemonConnected, let snap = snapshot else {
            return "AI Quota · Connecting"
        }
        guard let rec = snap.recommended else {
            return "Exhausted"
        }
        let shortModel = compactModelLabel(rec.familyName ?? rec.displayName)
        if let pct = usableNowPct(rec) {
            return "\(shortModel) · \(Int(pct.rounded()))%"
        }
        return "\(shortModel) · Ready"
    }

    func sortedWindows(_ windows: [QuotaWindow]) -> [QuotaWindow] {
        windows.sorted { a, b in
            let aSec = a.windowSec ?? inferredWindowSeconds(a.label)
            let bSec = b.windowSec ?? inferredWindowSeconds(b.label)
            if aSec != bSec { return aSec < bSec }
            return a.label.localizedCaseInsensitiveCompare(b.label) == .orderedAscending
        }
    }

    func usableNowPct(_ model: ModelQuota) -> Double? {
        if model.status != .available { return 0 }
        let windows = sortedWindows(model.windows)
        if windows.contains(where: { ($0.remainingPct ?? 100) <= 0 }) { return 0 }
        return windows.first?.remainingPct ?? model.remainingPct
    }

    private func inferredWindowSeconds(_ label: String) -> Int64 {
        let value = label.lowercased()
        if value.contains("5h") || value.contains("5-hour") || value.contains("rolling") { return 18_000 }
        if value.contains("daily") || value.contains("24h") { return 86_400 }
        if value.contains("weekly") { return 604_800 }
        if value.contains("month") || value.contains("30-day") { return 2_592_000 }
        return Int64.max
    }

    var prioritizedGroups: [PriorityModelGroup] {
        (snapshot?.priorityModels ?? []).filter { $0.priority > 0 }
    }

    var backupFreeGroups: [PriorityModelGroup] {
        (snapshot?.priorityModels ?? []).filter { $0.priority == 0 }
    }

    var lastCheckedLabel: String {
        guard let raw = snapshot?.generatedAt, !raw.isEmpty else {
            return daemonConnected ? "Live" : "Connecting…"
        }
        let fmt = ISO8601DateFormatter()
        fmt.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        let date = fmt.date(from: raw) ?? ISO8601DateFormatter().date(from: raw)
        guard let d = date else { return "Live" }
        let secs = max(0, Int(Date().timeIntervalSince(d)))
        if secs < 5 { return "Updated just now" }
        if secs < 60 { return "Updated \(secs)s ago" }
        return "Updated \(secs / 60)m ago"
    }

    var menuBarIcon: String {
        guard daemonConnected else { return "bolt.horizontal.circle" }
        guard snapshot?.recommended != nil else { return "exclamationmark.triangle.fill" }
        return "cpu.fill"
    }

    private func compactModelLabel(_ raw: String) -> String {
        let lower = raw.lowercased()
        if lower.contains("opus") { return "Opus" }
        if lower.contains("neon") { return "Neon" }
        if lower.contains("carbon") { return "Carbon" }
        if lower.contains("sonnet") { return "Sonnet" }
        if lower.contains("gpt") || lower.contains("codex") { return "Codex" }
        if lower.contains("deepseek") { return "DeepSeek" }
        if lower.contains("qwen") { return "Qwen" }
        if lower.contains("hydrogen") { return "Hydrogen" }
        return String(raw.split(separator: " ").first ?? Substring("AI"))
    }

    func start() {
        guard hasPingConsent else { return }
        Task {
            await ensureDaemonAndLoad()
        }
        sseTask?.cancel()
        sseTask = Task.detached { [baseURL] in
            while !Task.isCancelled {
                await self.consumeSSE(baseURL: baseURL)
                await MainActor.run { self.daemonConnected = false }
                await self.ensureDaemonAndLoad()
                try? await Task.sleep(nanoseconds: 3_000_000_000)
            }
        }
    }

    private func ensureDaemonAndLoad() async {
        if await fetchSnapshot() {
            return
        }
        tryAutoStartDaemon()
        for _ in 0..<15 {
            try? await Task.sleep(nanoseconds: 400_000_000)
            if await fetchSnapshot() {
                return
            }
        }
    }

    @discardableResult
    func fetchSnapshot() async -> Bool {
        guard let url = URL(string: "\(baseURL)/api/v1/snapshot") else { return false }
        do {
            let (data, resp) = try await URLSession.shared.data(from: url)
            guard let http = resp as? HTTPURLResponse, http.statusCode == 200 else {
                daemonConnected = false
                return false
            }
            let decoded = try JSONDecoder().decode(DashboardSnapshot.self, from: data)
            self.snapshot = decoded
            self.daemonConnected = true
            return true
        } catch {
            self.daemonConnected = false
            return false
        }
    }

    nonisolated private func consumeSSE(baseURL: String) async {
        guard let url = URL(string: "\(baseURL)/api/v1/events") else { return }
        do {
            let (bytes, resp) = try await URLSession.shared.bytes(from: url)
            guard let http = resp as? HTTPURLResponse, http.statusCode == 200 else { return }
            await MainActor.run { self.daemonConnected = true }

            var currentEvent = ""
            for try await line in bytes.lines {
                if line.hasPrefix("event:") {
                    currentEvent = line.dropFirst(6).trimmingCharacters(in: .whitespaces)
                } else if line.hasPrefix("data:") {
                    let raw = line.dropFirst(5).trimmingCharacters(in: .whitespaces)
                    if currentEvent == "snapshot.updated", let data = raw.data(using: .utf8) {
                        if let snap = try? JSONDecoder().decode(DashboardSnapshot.self, from: data) {
                            await MainActor.run {
                                self.snapshot = snap
                                self.daemonConnected = true
                                self.handleAlerts(snap.recentAlerts)
                            }
                        }
                    } else if currentEvent == "alert.quota_restored", let data = raw.data(using: .utf8),
                              let alert = try? JSONDecoder().decode(AlertEvent.self, from: data) {
                        await MainActor.run { self.deliverAlert(alert) }
                    }
                }
            }
        } catch {
            await MainActor.run { self.daemonConnected = false }
        }
    }

    private func handleAlerts(_ alerts: [AlertEvent]) {
        for alert in alerts { deliverAlert(alert) }
    }

    private func deliverAlert(_ alert: AlertEvent) {
        if let raw = alert.timestamp {
            let formatter = ISO8601DateFormatter()
            let date = formatter.date(from: raw) ?? {
                formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
                return formatter.date(from: raw)
            }()
            if let date, Date().timeIntervalSince(date) > 15 * 60 { return }
        }
        guard !alert.id.isEmpty, notifiedAlertIDs.insert(alert.id).inserted else { return }
        latestAlert = alert
        let alertID = alert.id
        let title = alert.title
        let message = alert.message
        UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound]) { granted, _ in
            guard granted else { return }
            let content = UNMutableNotificationContent()
            content.title = title
            content.body = message
            UNUserNotificationCenter.current().add(UNNotificationRequest(identifier: alertID, content: content, trigger: nil))
        }
    }

    func refreshNow(agentID: String? = nil) {
        isBusy = true
        Task {
            defer { isBusy = false }
            var path = "\(baseURL)/api/v1/refresh"
            if let ag = agentID, !ag.isEmpty {
                path += "?agent=\(ag)"
            }
            guard let url = URL(string: path) else { return }
            var req = URLRequest(url: url)
            req.httpMethod = "POST"
            req.timeoutInterval = 25
            if let (data, resp) = try? await URLSession.shared.data(for: req),
               let http = resp as? HTTPURLResponse, http.statusCode == 200,
               let snap = try? JSONDecoder().decode(DashboardSnapshot.self, from: data) {
                self.snapshot = snap
                self.daemonConnected = true
                showToast("Updated live quotas")
            }
        }
    }

    func probeModel(agentID: String, modelID: String) {
        isBusy = true
        showToast("Probing \(modelID)…")
        Task {
            defer { isBusy = false }
            guard let url = URL(string: "\(baseURL)/api/v1/probe") else { return }
            var req = URLRequest(url: url)
            req.httpMethod = "POST"
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.httpBody = try? JSONSerialization.data(withJSONObject: [
                "agent_id": agentID,
                "model_id": modelID,
            ])
            if let (data, resp) = try? await URLSession.shared.data(for: req),
               let http = resp as? HTTPURLResponse, http.statusCode == 200,
               let snap = try? JSONDecoder().decode(DashboardSnapshot.self, from: data) {
                self.snapshot = snap
                showToast("Probe finished")
            }
        }
    }

    func movePriority(key: String, displayName: String, delta: Int) {
        Task {
            guard let url = URL(string: "\(baseURL)/api/v1/priorities/move") else { return }
            var req = URLRequest(url: url)
            req.httpMethod = "POST"
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.httpBody = try? JSONSerialization.data(withJSONObject: [
                "key": key,
                "display_name": displayName,
                "delta": delta,
            ])
            if let (data, _) = try? await URLSession.shared.data(for: req),
               let snap = try? JSONDecoder().decode(DashboardSnapshot.self, from: data) {
                self.snapshot = snap
            }
        }
    }

    func resetBenchmarkPriorities() {
        Task {
            guard let url = URL(string: "\(baseURL)/api/v1/priorities/reset") else { return }
            var req = URLRequest(url: url)
            req.httpMethod = "POST"
            if let (data, _) = try? await URLSession.shared.data(for: req),
               let snap = try? JSONDecoder().decode(DashboardSnapshot.self, from: data) {
                self.snapshot = snap
                showToast("Reset to coding benchmark priorities")
            }
        }
    }

    func copyToClipboard(_ text: String) {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(text, forType: .string)
        showToast("Copied: \(text)")
    }

    func runInTerminal(_ command: String) {
        let home = FileManager.default.homeDirectoryForCurrentUser.path
        let dirURL = URL(fileURLWithPath: "\(home)/.config/aiq", isDirectory: true)
        try? FileManager.default.createDirectory(at: dirURL, withIntermediateDirectories: true)

        let scriptURL = dirURL.appendingPathComponent("aiq-launch.command")
        let scriptBody = """
        #!/usr/bin/env zsh -l
        export PATH="/opt/homebrew/bin:/usr/local/bin:$HOME/.local/bin:$HOME/.opencode/bin:$HOME/.bun/bin:$PATH"
        cd "$HOME"
        clear
        printf "\\033[1;32m▶ Running:\\033[0m %s\\n\\n" \(shellQuote(command))
        \(command)
        echo ""
        exec zsh -l
        """

        do {
            try scriptBody.write(to: scriptURL, atomically: true, encoding: .utf8)
            try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: scriptURL.path)

            if NSWorkspace.shared.open(scriptURL) {
                showToast("Opened in Terminal")
                return
            }

            let proc = Process()
            proc.executableURL = URL(fileURLWithPath: "/usr/bin/open")
            proc.arguments = ["-a", "Terminal", scriptURL.path]
            try proc.run()
            showToast("Opened in Terminal")
        } catch {
            copyToClipboard(command)
            showToast("Copied command (paste in Terminal)")
        }
    }

    private func shellQuote(_ s: String) -> String {
        "'" + s.replacingOccurrences(of: "'", with: "'\\''") + "'"
    }

    private func showToast(_ msg: String) {
        toastMessage = msg
        Task {
            try? await Task.sleep(nanoseconds: 2_600_000_000)
            if toastMessage == msg {
                toastMessage = nil
            }
        }
    }

    func openTUI() {
        if let bin = resolveAIQBinary() {
            runInTerminal(bin)
        } else {
            runInTerminal("aiq")
        }
    }

    private func resolveAIQBinary() -> String? {
        let home = FileManager.default.homeDirectoryForCurrentUser.path
        let bundleParent = Bundle.main.bundleURL
            .deletingLastPathComponent()
            .deletingLastPathComponent()
            .deletingLastPathComponent()
            .deletingLastPathComponent()
            .appendingPathComponent("aiq").path
        let candidates = [
            ProcessInfo.processInfo.environment["AIQ_BIN"] ?? "",
            bundleParent,
            "\(home)/.local/bin/aiq",
            "/opt/homebrew/bin/aiq",
            "/usr/local/bin/aiq",
        ]
        for path in candidates where !path.isEmpty && FileManager.default.isExecutableFile(atPath: path) {
            return path
        }
        return nil
    }

    private func tryAutoStartDaemon() {
        guard hasPingConsent else { return }
        guard Date().timeIntervalSince(lastDaemonStartAttempt) > 20 else { return }
        lastDaemonStartAttempt = Date()
        guard let path = resolveAIQBinary() else { return }
        let p = Process()
        p.executableURL = URL(fileURLWithPath: path)
        p.arguments = ["daemon", "run"]
        var env = ProcessInfo.processInfo.environment
        let home = FileManager.default.homeDirectoryForCurrentUser.path
        let nvmBins = (try? FileManager.default.contentsOfDirectory(atPath: "\(home)/.nvm/versions/node")) ?? []
        let extras = ["/opt/homebrew/bin", "/usr/local/bin", "\(home)/.local/bin", "\(home)/.opencode/bin", "\(home)/.bun/bin", "\(home)/.cargo/bin"] + nvmBins.map { "\(home)/.nvm/versions/node/\($0)/bin" }
        env["PATH"] = (extras + [env["PATH"] ?? "/usr/bin:/bin:/usr/sbin:/sbin"]).joined(separator: ":")
        p.environment = env
        try? p.run()
    }
}
