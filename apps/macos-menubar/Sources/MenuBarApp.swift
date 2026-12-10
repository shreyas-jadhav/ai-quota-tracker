import AppKit
import SwiftUI

@main
struct AIQMenuBarApp: App {
    @StateObject private var store = QuotaStore()

    var body: some Scene {
        MenuBarExtra {
            Group {
                if store.hasPingConsent {
                    LiquidGlassPopoverView(store: store)
                } else {
                    PingConsentView(store: store)
                }
            }
            .frame(width: 620, height: 720)
        } label: {
            HStack(spacing: 5) {
                Image(systemName: store.menuBarIcon)
                Text(store.menuBarLabel)
                    .font(.system(size: 13, weight: .semibold, design: .rounded))
            }
        }
        .menuBarExtraStyle(.window)
    }
}

struct PingConsentView: View {
    @ObservedObject var store: QuotaStore
    var body: some View {
        VStack(spacing: 18) {
            Image(systemName: "waveform.path")
                .font(.system(size: 38, weight: .medium))
                .foregroundStyle(.tint)
            Text("Allow a short model ping?")
                .font(.system(size: 22, weight: .bold, design: .rounded))
            Text("aiq can send a tiny ‘OK’ request to verify that a model exists and is usable. Without your agreement, aiq will not start checks or the background service.")
                .font(.system(size: 15))
                .multilineTextAlignment(.center)
                .foregroundStyle(.secondary)
            Button("Agree & Start") { store.agreeAndStart() }
                .buttonStyle(.borderedProminent)
                .controlSize(.large)
            Button("Decline & Quit") { store.declineAndQuit() }
                .buttonStyle(.bordered)
                .controlSize(.large)
        }
        .padding(36)
    }
}

enum MenuSection: String, CaseIterable, Identifiable {
    case models = "Best Models"
    case tools = "My Tools"
    case free = "Free Quota"

    var id: String { rawValue }

    var symbol: String {
        switch self {
        case .models: return "sparkles"
        case .tools: return "terminal"
        case .free: return "gift"
        }
    }
}

struct LiquidGlassPopoverView: View {
    @ObservedObject var store: QuotaStore
    @State private var section: MenuSection = .models
    @State private var editingOrder: Bool = false
    @State private var showExtraFree: Bool = false
    @Namespace private var navGlassNS

    var body: some View {
        ZStack {
            // Content Canvas: calm, legible, subtly luminous backdrop (no glass-on-glass muddling)
            LinearGradient(
                colors: [
                    Color(NSColor.windowBackgroundColor),
                    Color(NSColor.underPageBackgroundColor).opacity(0.55)
                ],
                startPoint: .top,
                endPoint: .bottom
            )
            .ignoresSafeArea()

            // Content Layer scrolls beneath the floating Liquid Glass chrome bars
            ScrollView(.vertical, showsIndicators: false) {
                VStack(alignment: .leading, spacing: 16) {
                    if let alert = store.latestAlert {
                        HStack(spacing: 10) {
                            Image(systemName: "bell.badge.fill").foregroundStyle(.orange)
                            VStack(alignment: .leading, spacing: 2) {
                                Text(alert.title).font(.system(size: 14, weight: .bold))
                                Text(alert.message).font(.system(size: 12)).foregroundStyle(.secondary)
                            }
                            Spacer()
                            Button { store.latestAlert = nil } label: { Image(systemName: "xmark.circle.fill") }
                                .buttonStyle(.plain)
                        }
                        .padding(12)
                        .background(.orange.opacity(0.10), in: RoundedRectangle(cornerRadius: 14))
                    }
                    if section == .models {
                        heroSpotlightCard
                    }

                    switch section {
                    case .models:
                        modelsContentLayer
                    case .tools:
                        toolsContentLayer
                    case .free:
                        freeTipsContentLayer
                    }
                }
                .padding(.horizontal, 20)
                .padding(.top, 10)
                .padding(.bottom, 18)
            }
            // Functional Layer (Top): Floating Liquid Glass navigation chrome above scrolling content
            .safeAreaInset(edge: .top, spacing: 0) {
                floatingGlassTopBar
            }
            // Functional Layer (Bottom): Floating Liquid Glass status & utility dock
            .safeAreaInset(edge: .bottom, spacing: 0) {
                floatingGlassBottomDock
            }
        }
    }

    // MARK: - Functional Layer: Floating Liquid Glass Top Chrome

    private var floatingGlassTopBar: some View {
        GlassEffectContainer(spacing: 12) {
            HStack(spacing: 10) {
                // Morphing segmented Liquid Glass capsule group
                HStack(spacing: 4) {
                    ForEach(MenuSection.allCases) { item in
                        let active = section == item
                        Button {
                            withAnimation(.spring(response: 0.32, dampingFraction: 0.82)) {
                                section = item
                            }
                        } label: {
                            HStack(spacing: 6) {
                                Image(systemName: item.symbol)
                                    .font(.system(size: 12.5, weight: .semibold))
                                Text(badgeTitle(for: item))
                                    .font(.system(size: 13, weight: active ? .semibold : .medium, design: .rounded))
                            }
                            .padding(.horizontal, 14)
                            .padding(.vertical, 8)
                            .contentShape(.capsule)
                        }
                        .buttonStyle(.plain)
                        .foregroundStyle(active ? .primary : .secondary)
                        .background {
                            if active {
                                Capsule()
                                    .fill(Color.primary.opacity(0.10))
                                    .glassEffectID("activeSectionPill", in: navGlassNS)
                            }
                        }
                    }
                }
                .padding(4)
                .glassEffect(.regular.interactive(), in: .capsule)

                Spacer()

                // Floating Liquid Glass refresh control
                Button {
                    store.refreshNow()
                } label: {
                    HStack(spacing: 6) {
                        if store.isBusy {
                            ProgressView()
                                .controlSize(.small)
                        } else {
                            Image(systemName: "arrow.clockwise")
                                .font(.system(size: 12.5, weight: .semibold))
                        }
                        Text("Refresh")
                            .font(.system(size: 12.5, weight: .medium, design: .rounded))
                    }
                }
                .buttonStyle(.glass)
                .controlSize(.regular)
                .help("Check live quotas from tools now")
            }
        }
        .padding(.horizontal, 20)
        .padding(.top, 14)
        .padding(.bottom, 10)
    }

    private func badgeTitle(for item: MenuSection) -> String {
        switch item {
        case .models:
            return "Best Models"
        case .tools:
            let n = store.snapshot?.agents.filter(\.installed).count ?? 0
            return n > 0 ? "My Tools · \(n)" : "My Tools"
        case .free:
            let n = store.snapshot?.tips.count ?? 0
            return n > 0 ? "Free Quota · \(n)" : "Free Quota"
        }
    }

    // MARK: - Content Layer: Hero Spotlight (Concentric Geometry: Outer R=24, Padding=16 -> Inner R=8 / Capsule)

    @ViewBuilder
    private var heroSpotlightCard: some View {
        if let snap = store.snapshot, let rec = snap.recommended {
            VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .center, spacing: 16) {
                CircularQuotaRing(percentage: store.usableNowPct(rec), status: rec.status)
                    .frame(width: 68, height: 68)

                VStack(alignment: .leading, spacing: 4) {
                    HStack(spacing: 6) {
                    Text("BEST AVAILABLE NOW")
                            .font(.system(size: 12, weight: .bold, design: .rounded))
                            .tracking(0.6)
                            .foregroundStyle(.secondary)
                        if let rank = snap.recommendedPriority, rank > 0 {
                            Text("· #\(rank) Coding Benchmark")
                                .font(.system(size: 11, weight: .semibold, design: .rounded))
                                .foregroundStyle(.secondary)
                        }
                    }

                    Text(rec.familyName ?? rec.displayName)
                        .font(.system(size: 22, weight: .bold, design: .rounded))
                        .lineLimit(1)

                    Text(heroSubtitle(for: rec))
                        .font(.system(size: 13, weight: .medium))
                        .foregroundStyle(.secondary)
                }

                Spacer(minLength: 8)

                if !rec.launchCommand.isEmpty {
                    let cmd = rec.launchCommand.joined(separator: " ")
                    VStack(alignment: .trailing, spacing: 8) {
                        // Single primary action on screen uses .glassProminent (restrained semantic tint)
                        Button {
                            store.runInTerminal(cmd)
                        } label: {
                            Label("Open in Terminal", systemImage: "arrow.up.forward.app.fill")
                                .font(.system(size: 13.5, weight: .semibold, design: .rounded))
                        }
                        .buttonStyle(.glassProminent)
                        .controlSize(.large)

                        Button {
                            store.copyToClipboard(cmd)
                        } label: {
                            HStack(spacing: 4) {
                                Image(systemName: "doc.on.doc")
                                    .font(.system(size: 10))
                                Text(cmd)
                                    .font(.system(size: 11, design: .monospaced))
                                    .lineLimit(1)
                            }
                            .foregroundStyle(.secondary)
                        }
                        .buttonStyle(.plain)
                        .help("Copy launch command")
                    }
                }
            }
            if !rec.windows.isEmpty {
                QuotaWindowStack(windows: store.sortedWindows(rec.windows))
            }
            }
            .padding(18)
            .background(
                RoundedRectangle(cornerRadius: 24, style: .continuous)
                    .fill(Color(NSColor.controlBackgroundColor).opacity(0.88))
            )
            .overlay(
                RoundedRectangle(cornerRadius: 24, style: .continuous)
                    .strokeBorder(Color.primary.opacity(0.08), lineWidth: 1)
            )
            .shadow(color: Color.black.opacity(0.05), radius: 12, x: 0, y: 4)
        } else if store.daemonConnected {
            HStack(spacing: 14) {
                Image(systemName: "exclamationmark.circle.fill")
                    .font(.system(size: 26))
                    .foregroundStyle(.red)
                VStack(alignment: .leading, spacing: 3) {
                    Text("No ranked models currently available")
                        .font(.system(size: 15, weight: .bold, design: .rounded))
                    Text("Unlock free no-login coding models in the Free Quota tab.")
                        .font(.system(size: 12.5))
                        .foregroundStyle(.secondary)
                }
                Spacer()
                Button("Explore Free Quota") {
                    section = .free
                }
                .buttonStyle(.glassProminent)
            }
            .padding(18)
            .background(
                RoundedRectangle(cornerRadius: 24, style: .continuous)
                    .fill(Color(NSColor.controlBackgroundColor).opacity(0.88))
            )
        }
    }

    private func heroSubtitle(for rec: ModelQuota) -> String {
        if let pct = rec.remainingPct {
            return "via \(rec.agentName) · \(Int((store.usableNowPct(rec) ?? pct).rounded()))% usable now"
        }
        return "Ready in \(rec.agentName)"
    }

    // MARK: - Section 1: Best Models (Clean Content Surface, Concentric R=20 -> Inner R=10)

    private var modelsContentLayer: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .center) {
                Text("Ranked by Coding Benchmarks")
                    .font(.system(size: 13, weight: .semibold, design: .rounded))
                    .foregroundStyle(.secondary)

                Spacer()

                if editingOrder {
                    Button("Benchmark Defaults") {
                        store.resetBenchmarkPriorities()
                    }
                    .buttonStyle(.glass)
                    .controlSize(.small)
                }

                Button {
                    withAnimation(.spring(response: 0.28, dampingFraction: 0.85)) {
                        editingOrder.toggle()
                    }
                } label: {
                    Label(editingOrder ? "Done" : "Reorder", systemImage: "arrow.up.arrow.down")
                        .font(.system(size: 12, weight: .medium, design: .rounded))
                }
                .buttonStyle(.glass)
                .controlSize(.small)
            }
            .padding(.horizontal, 4)

            ForEach(store.prioritizedGroups) { group in
                ConcentricModelCard(
                    group: group,
                    editingOrder: editingOrder,
                    store: store
                )
            }

            let backups = store.backupFreeGroups
            if !backups.isEmpty {
                Button {
                    withAnimation(.spring(response: 0.3, dampingFraction: 0.85)) {
                        showExtraFree.toggle()
                    }
                } label: {
                    HStack(spacing: 10) {
                        Image(systemName: showExtraFree ? "chevron.down" : "chevron.right")
                            .font(.system(size: 11, weight: .bold))
                            .foregroundStyle(.secondary)
                            .frame(width: 16)
                        Text("Additional Free Models (\(backups.count) available via OpenCode)")
                            .font(.system(size: 13.5, weight: .semibold, design: .rounded))
                        Spacer()
                        Text(showExtraFree ? "Hide" : "Show")
                            .font(.system(size: 12, weight: .medium))
                            .foregroundStyle(.secondary)
                    }
                    .padding(.horizontal, 16)
                    .padding(.vertical, 13)
                    .background(
                        RoundedRectangle(cornerRadius: 18, style: .continuous)
                            .fill(Color(NSColor.controlBackgroundColor).opacity(0.65))
                    )
                    .overlay(
                        RoundedRectangle(cornerRadius: 18, style: .continuous)
                            .strokeBorder(Color.primary.opacity(0.06), lineWidth: 1)
                    )
                }
                .buttonStyle(.plain)

                if showExtraFree {
                    ForEach(backups) { group in
                        ConcentricModelCard(
                            group: group,
                            editingOrder: true,
                            store: store
                        )
                    }
                }
            }
        }
    }

    // MARK: - Section 2: Installed Coding Tools

    private var toolsContentLayer: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text("Installed Coding Agents on This Mac")
                .font(.system(size: 13, weight: .semibold, design: .rounded))
                .foregroundStyle(.secondary)
                .padding(.horizontal, 4)

            if let agents = store.snapshot?.agents.filter(\.installed) {
                ForEach(agents) { ag in
                    VStack(alignment: .leading, spacing: 14) {
                        HStack(alignment: .center) {
                            VStack(alignment: .leading, spacing: 3) {
                                Text(ag.agentName)
                                    .font(.system(size: 17, weight: .bold, design: .rounded))
                                if let acc = ag.account, !acc.isEmpty {
                                    Text(acc)
                                        .font(.system(size: 12.5))
                                        .foregroundStyle(.secondary)
                                }
                            }
                            Spacer()
                            SemanticStatusBadge(status: ag.status)
                        }

                        if !ag.windows.isEmpty {
                            QuotaWindowStack(windows: store.sortedWindows(ag.windows))
                        }

                        HStack {
                            Text("\(ag.models.count) live models")
                                .font(.system(size: 12.5, weight: .medium))
                                .foregroundStyle(.secondary)
                            Spacer()
                            if ag.status == .notLoggedIn, !ag.loginCommand.isEmpty {
                                Button("Log In") {
                                    store.runInTerminal(ag.loginCommand.joined(separator: " "))
                                }
                                .buttonStyle(.glassProminent)
                                .tint(.orange)
                            } else if !ag.launchCommand.isEmpty {
                                Button {
                                    store.runInTerminal(ag.launchCommand.joined(separator: " "))
                                } label: {
                                    Label("Launch \(ag.binary)", systemImage: "terminal")
                                }
                                .buttonStyle(.glass)
                            }
                        }
                    }
                    .padding(18)
                    .background(
                        RoundedRectangle(cornerRadius: 22, style: .continuous)
                            .fill(Color(NSColor.controlBackgroundColor).opacity(0.86))
                    )
                    .overlay(
                        RoundedRectangle(cornerRadius: 22, style: .continuous)
                            .strokeBorder(Color.primary.opacity(0.07), lineWidth: 1)
                    )
                }
            }
        }
    }

    // MARK: - Section 3: Free Quota & Tool Unlocks

    private var freeTipsContentLayer: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text("Install Free No-Login & Free-Tier Coding Agents")
                .font(.system(size: 13, weight: .semibold, design: .rounded))
                .foregroundStyle(.secondary)
                .padding(.horizontal, 4)

            if let tips = store.snapshot?.tips, !tips.isEmpty {
                ForEach(tips) { tip in
                    // Outer R=22, Padding=16 -> Inner Command Box R=10 (strict concentricity)
                    VStack(alignment: .leading, spacing: 12) {
                        HStack(alignment: .center) {
                            Text(tip.toolName)
                                .font(.system(size: 16.5, weight: .bold, design: .rounded))
                            Spacer()
                            TipTagPill(text: tip.badge, highlight: tip.noLoginFree)
                        }

                        Text(tip.detail)
                            .font(.system(size: 13))
                            .foregroundStyle(.primary.opacity(0.85))
                            .fixedSize(horizontal: false, vertical: true)

                        if !tip.unlocksModels.isEmpty {
                            Text("Unlocks: " + tip.unlocksModels.joined(separator: " · "))
                                .font(.system(size: 12.5, weight: .semibold, design: .rounded))
                                .foregroundStyle(.secondary)
                        }

                        HStack(spacing: 8) {
                            Text(tip.command)
                                .font(.system(size: 12, design: .monospaced))
                                .lineLimit(1)
                                .truncationMode(.middle)
                                .padding(.horizontal, 12)
                                .padding(.vertical, 8)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .background(
                                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                                        .fill(Color.primary.opacity(0.05))
                                )

                            Button("Copy") {
                                store.copyToClipboard(tip.command)
                            }
                            .buttonStyle(.glass)

                            Button(tip.action == "LOGIN" ? "Log In" : "Install") {
                                store.runInTerminal(tip.command)
                            }
                            .buttonStyle(.glassProminent)
                        }
                    }
                    .padding(16)
                    .background(
                        RoundedRectangle(cornerRadius: 22, style: .continuous)
                            .fill(Color(NSColor.controlBackgroundColor).opacity(0.86))
                    )
                    .overlay(
                        RoundedRectangle(cornerRadius: 22, style: .continuous)
                            .strokeBorder(Color.primary.opacity(0.07), lineWidth: 1)
                    )
                }
            }
        }
    }

    // MARK: - Functional Layer: Floating Liquid Glass Bottom Dock

    private var floatingGlassBottomDock: some View {
        GlassEffectContainer(spacing: 10) {
            HStack(spacing: 10) {
                Circle()
                    .fill(store.daemonConnected ? Color.green : Color.orange)
                    .frame(width: 7, height: 7)

                if let toast = store.toastMessage {
                    Text(toast)
                        .font(.system(size: 12, weight: .medium, design: .rounded))
                        .lineLimit(1)
                } else {
                    Text("\(store.lastCheckedLabel) · Polls live every \(max(1, (store.snapshot?.pollIntervalSec ?? 300) / 60))m")
                        .font(.system(size: 12, weight: .medium, design: .rounded))
                        .foregroundStyle(.secondary)
                }

                Spacer()

                Button("Terminal TUI") {
                    store.openTUI()
                }
                .buttonStyle(.glass)
                .controlSize(.small)

                Button("Quit") {
                    NSApplication.shared.terminate(nil)
                }
                .buttonStyle(.glass)
                .controlSize(.small)
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 8)
            .glassEffect(.regular, in: .capsule)
        }
        .padding(.horizontal, 20)
        .padding(.vertical, 10)
    }
}

// MARK: - Concentric Model Card (Outer R=22, Padding=16 -> Inner Provider Row R=10)

struct ConcentricModelCard: View {
    let group: PriorityModelGroup
    let editingOrder: Bool
    @ObservedObject var store: QuotaStore

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .center, spacing: 12) {
                // Clean circular rank indicator
                Text(group.priority > 0 ? "\(group.priority)" : "+")
                    .font(.system(size: 13.5, weight: .bold, design: .rounded))
                    .foregroundStyle(group.priority > 0 ? .primary : .secondary)
                    .frame(width: 30, height: 30)
                    .background(
                        Circle()
                            .fill(Color.primary.opacity(0.07))
                    )

                VStack(alignment: .leading, spacing: 2) {
                    Text(group.displayName)
                        .font(.system(size: 17.5, weight: .bold, design: .rounded))
                    if let bench = group.benchmarkNote, !bench.isEmpty {
                        Text(bench)
                            .font(.system(size: 12))
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                    }
                }

                Spacer()

                if editingOrder {
                    HStack(spacing: 4) {
                        Button {
                            store.movePriority(key: group.key, displayName: group.displayName, delta: -1)
                        } label: {
                            Image(systemName: "chevron.up")
                                .font(.system(size: 11, weight: .bold))
                        }
                        .buttonStyle(.glass)
                        .controlSize(.small)

                        if group.priority > 0 {
                            Button {
                                store.movePriority(key: group.key, displayName: group.displayName, delta: 1)
                            } label: {
                                Image(systemName: "chevron.down")
                                    .font(.system(size: 11, weight: .bold))
                            }
                            .buttonStyle(.glass)
                            .controlSize(.small)
                        }
                    }
                }

                SemanticStatusBadge(status: group.status)
            }

            // Concentric inner provider surfaces (R_inner = 22 - 12 = 10pt continuous)
            VStack(spacing: 8) {
                ForEach(group.providers) { prov in
                    VStack(alignment: .leading, spacing: 8) {
                        HStack(alignment: .center) {
                            Text(prov.agentName)
                                .font(.system(size: 15, weight: .semibold, design: .rounded))
                            Text("· \(prov.displayName)")
                                .font(.system(size: 13.5))
                                .foregroundStyle(.secondary)
                                .lineLimit(1)

                            Spacer()

                            if prov.status == .notLoggedIn, !prov.loginCommand.isEmpty {
                                Button("Log In") {
                                    store.runInTerminal(prov.loginCommand.joined(separator: " "))
                                }
                                .buttonStyle(.glassProminent)
                                .tint(.orange)
                                .controlSize(.small)
                            } else {
                                Button("Ping") {
                                    store.probeModel(agentID: prov.agentID, modelID: prov.modelID)
                                }
                                .buttonStyle(.glass)
                                .controlSize(.small)
                                if !prov.launchCommand.isEmpty {
                                    Button("Open") {
                                        store.runInTerminal(prov.launchCommand.joined(separator: " "))
                                    }
                                    .buttonStyle(.glass)
                                    .controlSize(.small)
                                    .disabled(prov.status == .exhausted)
                                }
                            }
                        }

                        if !prov.windows.isEmpty {
                            QuotaWindowStack(windows: store.sortedWindows(prov.windows))
                        } else if let note = prov.probeNote, !note.isEmpty {
                            Text(note)
                                .font(.system(size: 12))
                                .foregroundStyle(.secondary)
                        }
                    }
                    .padding(11)
                    .background(
                        RoundedRectangle(cornerRadius: 10, style: .continuous)
                            .fill(Color.primary.opacity(0.035))
                    )
                }
            }
        }
        .padding(16)
        .background(
            RoundedRectangle(cornerRadius: 22, style: .continuous)
                .fill(Color(NSColor.controlBackgroundColor).opacity(0.86))
        )
        .overlay(
            RoundedRectangle(cornerRadius: 22, style: .continuous)
                .strokeBorder(Color.primary.opacity(0.07), lineWidth: 1)
        )
    }
}

// MARK: - Full-width quota window rows

struct QuotaWindowStack: View {
    let windows: [QuotaWindow]

    var body: some View {
        VStack(spacing: 10) {
            ForEach(windows, id: \.self) { win in
                if let pct = win.remainingPct {
                    HStack(spacing: 10) {
                        Text(windowTitle(win))
                            .font(.system(size: 13, weight: .semibold, design: .rounded))
                            .frame(width: 104, alignment: .leading)
                        GeometryReader { geo in
                            ZStack(alignment: .leading) {
                                Capsule().fill(Color.primary.opacity(0.09))
                                Capsule().fill(gaugeTint(for: pct))
                                    .frame(width: max(4, geo.size.width * CGFloat(min(100, max(0, pct)) / 100.0)))
                            }
                        }
                        .frame(height: 12)
                        HStack(spacing: 4) {
                            Text("\(Int(pct.rounded()))%")
                                .font(.system(size: 14, weight: .bold, design: .rounded))
                                .monospacedDigit()
                            if let reset = win.resetsInText, !reset.isEmpty {
                                Text("· \(reset)")
                                    .font(.system(size: 11.5, weight: .medium))
                                    .foregroundStyle(.secondary)
                                    .lineLimit(1)
                            }
                        }
                        .frame(width: 118, alignment: .trailing)
                    }
                }
            }
        }
    }

    private func windowTitle(_ win: QuotaWindow) -> String {
        let label = win.label.lowercased()
        let seconds = win.windowSec ?? (label.contains("5h") || label.contains("rolling") ? 18_000 : 0)
        if seconds > 0 && seconds <= 21_600 { return "Current · 5h" }
        if label.contains("daily") || seconds == 86_400 { return "Current · 24h" }
        if label.contains("weekly") || seconds == 604_800 { return "Weekly" }
        if label.contains("month") || seconds >= 2_000_000 { return "Current · 30d" }
        return win.label
    }

    private func gaugeTint(for pct: Double) -> Color {
        if pct > 30 { return .green }
        if pct > 0 { return .orange }
        return .red
    }
}

// MARK: - Circular Hero Quota Ring & Restrained Semantic Pills

struct CircularQuotaRing: View {
    let percentage: Double?
    let status: AvailabilityStatus

    var body: some View {
        let pct = min(100, max(0, percentage ?? 100))
        let ringColor: Color = {
            if status != .available { return .red }
            if pct > 30 { return .green }
            return .orange
        }()

        ZStack {
            Circle()
                .stroke(Color.primary.opacity(0.08), lineWidth: 5.5)

            Circle()
                .trim(from: 0, to: CGFloat(pct / 100.0))
                .stroke(
                    ringColor,
                    style: StrokeStyle(lineWidth: 5.5, lineCap: .round)
                )
                .rotationEffect(.degrees(-90))

            if let p = percentage {
                Text("\(Int(p.rounded()))%")
                    .font(.system(size: 13.5, weight: .bold, design: .rounded))
            } else {
                Image(systemName: "checkmark")
                    .font(.system(size: 15, weight: .bold))
                    .foregroundStyle(ringColor)
            }
        }
    }
}

struct SemanticStatusBadge: View {
    let status: AvailabilityStatus

    var body: some View {
        let dotColor: Color = {
            switch status {
            case .available: return .green
            case .exhausted: return .red
            case .notLoggedIn: return .orange
            }
        }()

        HStack(spacing: 5) {
            Circle()
                .fill(dotColor)
                .frame(width: 6.5, height: 6.5)
            Text(status.rawValue)
                .font(.system(size: 10.5, weight: .semibold, design: .rounded))
                .foregroundStyle(.primary.opacity(0.85))
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 5)
        .background(
            Capsule()
                .fill(Color.primary.opacity(0.06))
        )
    }
}

struct TipTagPill: View {
    let text: String
    let highlight: Bool

    var body: some View {
        HStack(spacing: 5) {
            if highlight {
                Image(systemName: "sparkles")
                    .font(.system(size: 10, weight: .bold))
                    .foregroundStyle(.teal)
            }
            Text(text)
                .font(.system(size: 10.5, weight: .semibold, design: .rounded))
                .foregroundStyle(highlight ? .teal : .secondary)
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 5)
        .background(
            Capsule()
                .fill(highlight ? Color.teal.opacity(0.12) : Color.primary.opacity(0.06))
        )
    }
}
