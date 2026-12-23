studyPal is a Go core (`core/`) inside a native SwiftUI app (`app/`) for macOS 14+ and iOS 17+. README.md describes the layout.

## Commands

- Core: from `core/`, `gofmt -l .`, `go vet ./...`, `go test -race ./...`
- App: `xcodebuild -project app/studyPal.xcodeproj -scheme studyPal -destination 'platform=macOS,arch=arm64' test`; for the iPhone use `-destination 'platform=iOS Simulator,name=iPhone 17'`. Building the app builds the core.
- API without the app: `go run ./cmd/studypal-server -data <empty folder>` from `core/`

## Rules

- Business logic lives in Go. Swift code shows it and provides what only the system can: keychain, EventKit, opening links, the system proxy.
- The app calls the core by HTTP path through `CoreClient`; a new feature is a route in `core/internal/api` plus a model in `app/studyPal/Models`. After a write, call `model.changed()` so that every page reloads.
- Users upgrade in place. Never change what an existing database, keychain item or calendar entry looks like without a migration: database migrations are appended to the list in `core/internal/db`, never edited.
- `core/internal/syscal` hashes calendar items as JSON; changing their fields or their order rewrites every entry in the user's calendar.
- Reminders are alarms in the system calendar. Don't add anything that needs the app to run in the background.
- Text the user sees is in Chinese; code and comments are in English.
- When trying things out, set `STUDYPAL_DATA_DIR` to a throwaway folder: the app then leaves the keychain, the system calendar and the network sync alone. The user's data is in `~/Library/Application Support/app.studypal.desktop`.
- `STUDYPAL_SNAPSHOT=<file.png>` (debug builds, Mac) saves a picture of the window and quits; `STUDYPAL_PAGE` picks the page.
