import SwiftUI
import AppKit

public typealias Bridge = @convention(c) (UnsafePointer<CChar>) -> UnsafeMutablePointer<CChar>?
private struct Download: Decodable, Identifiable {
    let id, name: String
}
private struct Snapshot: Decodable {
    let profile, mode, folder: String
    let visual: String?
    let sound, preview, monthly: Bool
    let files: [Download]
}
private final class PanelModel: ObservableObject {
    @Published var data: Snapshot?
    @Published var error = false
    let bridge: Bridge
    init(_ bridge: @escaping Bridge) { self.bridge = bridge; reload() }
    func call(_ action: String, _ value: String = "", _ enabled: Bool = false) -> Data {
        let args: [String: Any] = ["action": action, "value": value, "enabled": enabled, "profile": data?.profile ?? ""]
        guard let json = try? JSONSerialization.data(withJSONObject: args),
              let ptr = String(decoding: json, as: UTF8.self).withCString(bridge) else { return Data() }
        defer { free(ptr) }
        return Data(bytes: ptr, count: strlen(ptr))
    }
    func reload() {
        data = try? JSONDecoder().decode(Snapshot.self, from: call("load"))
        if data == nil { error = true }
    }
    func change(_ action: String, _ value: String = "", _ enabled: Bool = false) {
        error = call(action, value, enabled) != Data("true".utf8)
        reload()
    }
    func flag(_ name: String, _ current: Bool) -> Binding<Bool> {
        Binding(get: { current }, set: { self.change(name, "", $0) })
    }
}
private struct Usage: View {
    @State private var text = "Measuring native process…"
    var body: some View {
        Text(text).font(.caption).foregroundColor(.secondary).monospacedDigit().task {
            var previous = clock()
            var start = ProcessInfo.processInfo.systemUptime
            while !Task.isCancelled {
                do { try await Task.sleep(nanoseconds: 3000000000) } catch { return }
                let now = ProcessInfo.processInfo.systemUptime
                let ticks = clock()
                let cpu = Double(ticks - previous) * 100 / Double(CLOCKS_PER_SEC) / max(now - start, 0.1)
                previous = ticks
                start = now
                var info = mach_task_basic_info()
                var count = mach_msg_type_number_t(MemoryLayout<mach_task_basic_info>.size / 4)
                let status = withUnsafeMutablePointer(to: &info) { ptr in
                    ptr.withMemoryRebound(to: integer_t.self, capacity: Int(count)) {
                        task_info(mach_task_self_, task_flavor_t(MACH_TASK_BASIC_INFO), $0, &count)
                    }
                }
                if status == KERN_SUCCESS {
                    text = String(format: "Native only (excludes WebKit)   CPU %.1f%%   RAM %.0f MB", cpu, Double(info.resident_size)/1048576)
                }
            }
        }
    }
}
private struct DeskPanel: View {
    @ObservedObject var model: PanelModel
    @State var tab: Int
    @State private var confirm = false
    @State private var query = ""
    var body: some View {
        VStack {
            if let s = model.data {
                TabView(selection: $tab) {
                    Form {
                        Picker("Memory", selection: Binding(get: { s.mode }, set: { model.change("mode", $0) })) {
                            Text("Balanced").tag("balanced")
                            Text("Performance").tag("performance")
                            Text("Saver").tag("saver")
                        }.pickerStyle(.segmented)
                        Text(s.mode == "saver" ? "Allow a safe reload after 15 minutes hidden or minimized." :
                             s.mode == "performance" ? "Trim cached content only under critical memory pressure." :
                             "Trim hidden content under memory pressure. Keep chats loaded.")
                            .font(.callout).foregroundColor(.secondary)
                        Divider()
                        Picker("Light visuals", selection: Binding(get: { (s.visual ?? "").isEmpty ? "auto" : s.visual! }, set: { model.change("visual", $0) })) {
                            Text("On battery").tag("auto")
                            Text("Always").tag("light")
                            Text("Never").tag("normal")
                        }.pickerStyle(.segmented)
                        Text("Use a plain chat background and reduce message animation.").font(.callout).foregroundColor(.secondary)
                        Toggle("Play notification sounds", isOn: model.flag("sound", s.sound))
                        Toggle("Show message text in notifications", isOn: model.flag("preview", s.preview))
                        Divider()
                        Toggle("Group downloads by month", isOn: model.flag("monthly", s.monthly))
                        HStack {
                            Text(s.folder).lineLimit(1).truncationMode(.middle).help(s.folder)
                            Button("Choose…") {
                                let panel = NSOpenPanel()
                                panel.canChooseDirectories = true
                                panel.canChooseFiles = false
                                panel.canCreateDirectories = true
                                if panel.runModal() == .OK, let path = panel.url?.path { model.change("folder", path) }
                            }
                        }
                    }.padding(22).tabItem { Label("General", systemImage: "gearshape") }.tag(0)
                    VStack {
                        TextField("Search recent downloads", text: $query)
                        List(s.files.filter { query.isEmpty || $0.name.localizedCaseInsensitiveContains(query) }) { file in
                            HStack {
                                Image(systemName: "doc")
                                Text(file.name).lineLimit(1).truncationMode(.middle).help(file.name)
                                Spacer()
                                if ["doc","docx","xls","xlsx","ppt","pptx","csv","txt","rtf","pdf"].contains((file.name as NSString).pathExtension.lowercased()) {
                                    Button("Quick Look") { model.change("look", file.id) }
                                }
                                Button("Show in Finder") { model.change("reveal", file.id) }
                            }.buttonStyle(.borderless).padding(.vertical, 4)
                        }.overlay(Group { if s.files.isEmpty { Text("No recent downloads").foregroundColor(.secondary) } })
                        HStack {
                            Button("Refresh") { model.reload() }
                            Spacer()
                            Button("Clear History…") { confirm = true }.disabled(s.files.isEmpty)
                        }.alert("Clear this account’s download history?", isPresented: $confirm) {
                            Button("Cancel", role: .cancel) {}
                            Button("Clear", role: .destructive) { model.change("clear") }
                        } message: { Text("Files will stay on disk.") }
                    }.padding().tabItem { Label("Downloads", systemImage: "arrow.down.circle") }.tag(1)
                }
            }
            if tab == 0 { Usage() }
            if model.error { Text("Action unavailable. Check the active account, file or folder and try again.").foregroundColor(.red) }
        }.padding().frame(minWidth: 600, minHeight: 440)
    }
}
private var deskWindow: NSWindow?
@_cdecl("deskShowPanel")
public func deskShowPanel(_ bridge: @escaping Bridge, _ tab: Int32) {
    if tab < 0 { deskWindow?.close(); deskWindow = nil; return }
    let panel = DeskPanel(model: PanelModel(bridge), tab: Int(tab))
    let window = deskWindow ?? NSWindow(contentRect: NSRect(x: 0, y: 0, width: 650, height: 460),
        styleMask: [.titled, .closable, .resizable, .miniaturizable], backing: .buffered, defer: false)
    window.isReleasedWhenClosed = false
    window.title = "WhatsApp Desk"
    window.contentView = NSHostingView(rootView: panel)
    if deskWindow == nil { window.center() }
    deskWindow = window
    NSApp.activate(ignoringOtherApps: true)
    window.makeKeyAndOrderFront(nil)
}
