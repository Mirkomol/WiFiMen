import AppKit
import ServiceManagement
import UserNotifications
import WebKit

// MARK: - Words

let words: [String: [String: String]] = [
    "uz": ["new_device": "Yangi qurilma ulandi", "internet_down": "Internet uzildi", "internet_up": "Internet qaytdi", "open": "WiFiMen oynasi", "why": "Nega sekin?", "login": "Modem paroli…", "atLogin": "Mac yonganda ishga tushsin",
           "quit": "Chiqish", "down": "Yuklab olinyapti", "up": "Yuborilyapti", "today": "Bugun jami", "noData": "O‘lchanyapti…",
           "title": "Modemga kirish", "text": "Login va parol odatda modem ostidagi yorliqda yozilgan. Ular faqat shu Mac’ning Keychain’ida saqlanadi.",
           "user": "Login", "password": "Parol", "save": "Kirish", "cancel": "Bekor qilish", "checking": "Tekshirilyapti…",
           "failed": "Modemga kirib bölmadi", "stopped": "WiFiMen ishga tushmadi", "retry": "Qayta urinish", "reload": "Yangilash"],
    "ru": ["new_device": "Подключилось новое устройство", "internet_down": "Интернет пропал", "internet_up": "Интернет вернулся", "open": "Окно WiFiMen", "why": "Почему медленно?", "login": "Пароль модема…", "atLogin": "Запускать при входе в Mac",
           "quit": "Выйти", "down": "Загрузка", "up": "Отдача", "today": "Всего за сегодня", "noData": "Измеряем…",
           "title": "Вход в модем", "text": "Логин и пароль обычно указаны на наклейке под модемом. Они хранятся только в Связке ключей этого Mac.",
           "user": "Логин", "password": "Пароль", "save": "Войти", "cancel": "Отмена", "checking": "Проверяем…",
           "failed": "Не удалось войти в модем", "stopped": "WiFiMen не запустился", "retry": "Повторить", "reload": "Обновить"],
    "en": ["new_device": "A new device joined", "internet_down": "The internet went down", "internet_up": "The internet is back", "open": "WiFiMen window", "why": "Why is it slow?", "login": "Modem password…", "atLogin": "Start when you log in",
           "quit": "Quit", "down": "Downloading", "up": "Uploading", "today": "Total today", "noData": "Measuring…",
           "title": "Sign in to the modem", "text": "The user name and password are usually on the label under the modem. They are kept only in this Mac’s Keychain.",
           "user": "User name", "password": "Password", "save": "Sign in", "cancel": "Cancel", "checking": "Checking…",
           "failed": "Could not sign in to the modem", "stopped": "WiFiMen did not start", "retry": "Try again", "reload": "Reload"],
]
var language = UserDefaults.standard.string(forKey: "lang") ?? "uz"
func L(_ key: String) -> String { (words[language]?[key] ?? key) }

// MARK: - The bundled server

let program = Bundle.main.url(forResource: "wifimen", withExtension: nil)!
let demo = CommandLine.arguments.contains("--demo")

/// Runs a wifimen command, feeding it input, and returns its status and errors.
func run(_ arguments: [String], input: String = "") async -> (Int32, String) {
    await withCheckedContinuation { done in
        DispatchQueue.global().async {
            let process = Process(), stdin = Pipe(), stderr = Pipe()
            process.executableURL = program
            process.arguments = arguments
            process.standardInput = stdin
            process.standardError = stderr
            process.standardOutput = FileHandle.nullDevice
            do { try process.run() } catch { return done.resume(returning: (-1, error.localizedDescription)) }
            stdin.fileHandleForWriting.write(Data(input.utf8))
            try? stdin.fileHandleForWriting.close()
            let message = String(decoding: stderr.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self)
            process.waitUntilExit()
            done.resume(returning: (process.terminationStatus, message))
        }
    }
}

@MainActor
final class Server {
    private var process: Process?
    private var keepAlive: Pipe? // closing it makes the server exit
    private(set) var url: URL?

    /// Starts serving and returns the panel's address. A fixed port keeps the
    /// web view's settings between launches; any free one is the fallback.
    func start() async -> URL? {
        stop()
        for port in [47815, 0] {
            let process = Process(), stdin = Pipe(), stdout = Pipe()
            process.executableURL = program
            process.arguments = (demo ? ["-demo"] : []) + ["-with-parent", "-listen", "127.0.0.1:\(port)", "serve"]
            process.standardInput = stdin
            process.standardOutput = stdout
            guard (try? process.run()) != nil else { return nil }
            let line = await Task.detached { String(decoding: stdout.fileHandleForReading.availableData, as: UTF8.self) }.value
            if let start = line.range(of: "http://"), let found = URL(string: line[start.lowerBound...].trimmingCharacters(in: .whitespacesAndNewlines)) {
                self.process = process
                keepAlive = stdin
                url = found
                return found
            }
            process.terminate()
        }
        return nil
    }

    func stop() {
        try? keepAlive?.fileHandleForWriting.close()
        process?.terminate()
        process = nil
        url = nil
    }
}

// MARK: - Window

/// The top strip of the window drags it, since the web view reaches the top.
final class DragStrip: NSView {
    override func mouseDown(with event: NSEvent) {
        if event.clickCount == 2 { window?.performZoom(nil) } else { window?.performDrag(with: event) }
    }
}

struct State: Decodable {
    struct Sample: Decodable { let down, up: Double }
    struct Day: Decodable { let down, up: Double }
    struct Event: Decodable { let id: Int; let kind: String; let mac: String?; let minutes: Int? }
    let events: [Event]
    let live: [Sample]
    let today: Day
}

@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate, NSMenuDelegate, UNUserNotificationCenterDelegate, WKScriptMessageHandler, WKNavigationDelegate {
    private let server = Server()
    private var window: NSWindow!
    private var web: WKWebView!
    private var status: NSStatusItem!
    private var latest: State?

    func applicationDidFinishLaunching(_: Notification) {
        NSApp.mainMenu = mainMenu()

        window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 1040, height: 760),
                          styleMask: [.titled, .closable, .miniaturizable, .resizable, .fullSizeContentView], backing: .buffered, defer: false)
        window.title = "WiFiMen"
        window.titleVisibility = .hidden
        window.titlebarAppearsTransparent = true
        window.minSize = NSSize(width: 760, height: 560)
        window.isReleasedWhenClosed = false
        window.center()
        window.setFrameAutosaveName("main")

        let config = WKWebViewConfiguration()
        config.userContentController.add(self, name: "lang")
        config.userContentController.addUserScript(WKUserScript(
            source: "document.documentElement.classList.add('app')", injectionTime: .atDocumentStart, forMainFrameOnly: true))
        web = WKWebView(frame: .zero, configuration: config)
        web.navigationDelegate = self
        web.setValue(false, forKey: "drawsBackground") // lets the material show through

        let material = NSVisualEffectView()
        material.material = .sidebar
        material.blendingMode = .behindWindow
        let strip = DragStrip()
        for view in [web!, strip] {
            view.translatesAutoresizingMaskIntoConstraints = false
            material.addSubview(view)
        }
        NSLayoutConstraint.activate([
            web.leadingAnchor.constraint(equalTo: material.leadingAnchor), web.trailingAnchor.constraint(equalTo: material.trailingAnchor),
            web.topAnchor.constraint(equalTo: material.topAnchor), web.bottomAnchor.constraint(equalTo: material.bottomAnchor),
            strip.leadingAnchor.constraint(equalTo: material.leadingAnchor), strip.trailingAnchor.constraint(equalTo: material.trailingAnchor),
            strip.topAnchor.constraint(equalTo: material.topAnchor), strip.heightAnchor.constraint(equalToConstant: 28),
        ])
        window.contentView = material

        status = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
        status.button?.image = NSImage(systemSymbolName: "wifi", accessibilityDescription: "WiFiMen")
        status.button?.imagePosition = .imageLeading
        status.button?.font = .monospacedDigitSystemFont(ofSize: 12, weight: .regular)
        let menu = NSMenu()
        menu.delegate = self
        status.menu = menu

        let center = UNUserNotificationCenter.current()
        center.delegate = self
        center.requestAuthorization(options: [.alert, .sound]) { _, _ in }

        showWindow()
        Task {
            if !demo, await run(["has-login"]).0 != 0, !(await signIn()) { return NSApp.terminate(nil) }
            await load()
        }
        Timer.scheduledTimer(withTimeInterval: 5, repeats: true) { _ in
            Task { @MainActor [weak self] in await self?.poll() }
        }
    }

    private func load() async {
        guard let url = await server.start() else {
            let alert = NSAlert()
            alert.messageText = L("stopped")
            alert.addButton(withTitle: L("retry"))
            alert.addButton(withTitle: L("quit"))
            if alert.runModal() == .alertFirstButtonReturn { return await load() }
            return NSApp.terminate(nil)
        }
        web.load(URLRequest(url: url))
    }

    /// Asks for the modem login until it works or the user gives up.
    private func signIn() async -> Bool {
        var problem = ""
        var user = ""
        while true {
            let name = NSTextField(string: user), password = NSSecureTextField(string: "")
            name.placeholderString = L("user")
            password.placeholderString = L("password")
            let stack = NSStackView(views: [name, password])
            stack.orientation = .vertical
            stack.frame = NSRect(x: 0, y: 0, width: 260, height: 56)
            for field in [name, password] { field.widthAnchor.constraint(equalToConstant: 260).isActive = true }
            let alert = NSAlert()
            alert.messageText = problem.isEmpty ? L("title") : L("failed")
            alert.informativeText = problem.isEmpty ? L("text") : problem
            alert.accessoryView = stack
            alert.addButton(withTitle: L("save"))
            alert.addButton(withTitle: L("cancel"))
            alert.window.initialFirstResponder = name
            NSApp.activate(ignoringOtherApps: true)
            guard alert.runModal() == .alertFirstButtonReturn else { return false }
            user = name.stringValue
            let (code, message) = await run(["login"], input: "\(user)\n\(password.stringValue)\n")
            if code == 0 { return true }
            problem = message.trimmingCharacters(in: .whitespacesAndNewlines)
        }
    }

    private func poll() async {
        guard let base = server.url,
              let (data, _) = try? await URLSession.shared.data(from: base.appending(path: "api/state")),
              let state = try? JSONDecoder().decode(State.self, from: data) else {
            latest = nil
            status.button?.title = ""
            return
        }
        latest = state
        announce(state.events)
        status.button?.title = state.live.last.map { String(format: " ↓%.1f ↑%.1f", $0.down, $0.up) } ?? ""
    }

    /// Shows each event once, also across restarts.
    private func announce(_ events: [State.Event]) {
        let key = demo ? "demoEvent" : "lastEvent"
        let seen = UserDefaults.standard.integer(forKey: key)
        for event in events.reversed() where event.id > seen {
            let content = UNMutableNotificationContent()
            content.title = L(event.kind)
            content.body = event.mac ?? event.minutes.map { "\($0) min" } ?? ""
            content.sound = .default
            UNUserNotificationCenter.current().add(UNNotificationRequest(identifier: "\(key)-\(event.id)", content: content, trigger: nil))
        }
        if let newest = events.first?.id, newest > seen { UserDefaults.standard.set(newest, forKey: key) }
    }

    nonisolated func userNotificationCenter(_: UNUserNotificationCenter, willPresent _: UNNotification) async -> UNNotificationPresentationOptions {
        [.banner, .sound]
    }

    nonisolated func userNotificationCenter(_: UNUserNotificationCenter, didReceive _: UNNotificationResponse) async {
        await showWindow()
    }

    // The menu bar menu is rebuilt each time it opens.
    func menuNeedsUpdate(_ menu: NSMenu) {
        menu.removeAllItems()
        if let state = latest, let now = state.live.last {
            let total = (state.today.down + state.today.up) / 1e9
            for line in [String(format: "%@: %.1f Mbit/s", L("down"), now.down), String(format: "%@: %.1f Mbit/s", L("up"), now.up),
                         String(format: "%@: %.2f GB", L("today"), total)] {
                menu.addItem(withTitle: line, action: nil, keyEquivalent: "")
            }
        } else {
            menu.addItem(withTitle: L("noData"), action: nil, keyEquivalent: "")
        }
        menu.addItem(.separator())
        menu.addItem(item(L("open"), #selector(showWindow), "o"))
        menu.addItem(item(L("why"), #selector(showWhy), ""))
        menu.addItem(.separator())
        let atLogin = item(L("atLogin"), #selector(toggleAtLogin), "")
        atLogin.state = SMAppService.mainApp.status == .enabled ? .on : .off
        menu.addItem(atLogin)
        if !demo { menu.addItem(item(L("login"), #selector(changeLogin), "")) }
        menu.addItem(.separator())
        menu.addItem(withTitle: L("quit"), action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q")
    }

    private func item(_ title: String, _ action: Selector, _ key: String) -> NSMenuItem {
        let item = NSMenuItem(title: title, action: action, keyEquivalent: key)
        item.target = self
        return item
    }

    private func mainMenu() -> NSMenu {
        let main = NSMenu()
        func add(_ title: String, _ items: [NSMenuItem]) {
            let holder = NSMenuItem()
            holder.submenu = NSMenu(title: title)
            items.forEach { holder.submenu?.addItem($0) }
            main.addItem(holder)
        }
        func plain(_ title: String, _ action: Selector, _ key: String) -> NSMenuItem { NSMenuItem(title: title, action: action, keyEquivalent: key) }
        add("WiFiMen", [plain(L("quit"), #selector(NSApplication.terminate(_:)), "q")])
        add("Edit", [plain("Cut", #selector(NSText.cut(_:)), "x"), plain("Copy", #selector(NSText.copy(_:)), "c"),
                     plain("Paste", #selector(NSText.paste(_:)), "v"), plain("Select All", #selector(NSText.selectAll(_:)), "a")])
        add("View", [item(L("reload"), #selector(reload), "r")])
        add("Window", [plain("Minimize", #selector(NSWindow.performMiniaturize(_:)), "m"), plain("Close", #selector(NSWindow.performClose(_:)), "w")])
        return main
    }

    @objc private func showWindow() {
        NSApp.setActivationPolicy(.regular)
        window.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
    }

    @objc private func showWhy() {
        showWindow()
        web.evaluateJavaScript("location.hash = 'why'")
    }

    @objc private func reload() { web.reload() }

    @objc private func changeLogin() {
        Task { if await signIn() { await load() } }
    }

    @objc private func toggleAtLogin() {
        let service = SMAppService.mainApp
        do {
            if service.status == .enabled { try service.unregister() } else { try service.register() }
        } catch {
            NSAlert(error: error).runModal()
        }
    }

    func userContentController(_: WKUserContentController, didReceive message: WKScriptMessage) {
        guard let code = message.body as? String, words[code] != nil, code != language else { return }
        language = code
        UserDefaults.standard.set(code, forKey: "lang")
    }

    // Only the panel itself is shown here; the speed tests open in the browser.
    func webView(_: WKWebView, decidePolicyFor action: WKNavigationAction) async -> WKNavigationActionPolicy {
        guard let url = action.request.url else { return .cancel }
        if url.host == "127.0.0.1" { return .allow }
        if action.navigationType == .linkActivated, url.scheme == "https", ["www.speedtest.net", "fast.com"].contains(url.host) {
            NSWorkspace.shared.open(url)
        }
        return .cancel
    }

    // Closing the window leaves the app measuring from the menu bar.
    func applicationShouldTerminateAfterLastWindowClosed(_: NSApplication) -> Bool {
        NSApp.setActivationPolicy(.accessory)
        return false
    }

    func applicationShouldHandleReopen(_: NSApplication, hasVisibleWindows _: Bool) -> Bool {
        showWindow()
        return true
    }

    func applicationWillTerminate(_: Notification) { server.stop() }
}

MainActor.assumeIsolated {
    let app = NSApplication.shared
    let delegate = AppDelegate()
    app.delegate = delegate
    app.setActivationPolicy(.regular)
    withExtendedLifetime(delegate) { app.run() } // NSApplication keeps only a weak reference
}
