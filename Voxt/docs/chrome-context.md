# Chrome text in a task draft (macOS preview)

1. Use Chrome 144 or newer and enable remote debugging in chrome://inspect/#remote-debugging. Chrome grants broad access to the existing browser session. Use only with a build you trust. Turn off remote debugging when you finish.
2. Keep the desired HTTPS tab selected. Allow Voxt Accessibility access so it can identify that page. In a task draft click the globe, then review the exact hostname. Deny cancels. Allow once applies to this read. Always allow skips the Voxt dialog for future explicit clicks for this hostname. Reset saved sites from the Voxt menu bar. Chrome can still request its own confirmation.
3. Check the attached hostname and hover for a text excerpt. Remove the source with ×. Sending includes the extracted text with the task for the configured service. Page text can include sensitive information. No automatic send.

This build reads the main document only. It matches the active address against Chrome tab metadata, refuses duplicate URLs, checks the main document identity and extracts up to 12,000 UTF-16 code units plus a truncation mark. It skips common login and payment forms and does not request cookies. It does not click, type, capture screenshots or navigate. A browser page uses the existing attachment slot. This preview does not include the separate voice-wake experiment.

Tests use a loopback WebSocket stub and fake task runs. Live Chrome approval, macOS Accessibility and logged-in sites require manual verification.
