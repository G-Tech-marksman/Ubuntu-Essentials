# Ubuntu Essentials for Windows · Mohammed Haidar

[Download the x64 dashboard](UbuntuEssentials.exe) · [Mohammed Haidar on GitHub](https://github.com/mhdhaidarah)

The portable desktop app needs Windows 10 or 11 and Microsoft Edge WebView2 Runtime. Keep the unsigned executable in a folder you own. Run it as a regular user.

## Connect

1. Enter your Ubuntu host, username and SSH port. Use a password or leave the field empty for a saved password or default unencrypted key under ~/.ssh.
2. Select **Test SSH**. Verify the displayed fingerprint independently before trusting a new server. The built-in client maintains separate host pins from OpenSSH. It refuses changed keys. For a legitimate rotation, verify the change with the administrator before removing the corresponding UbuntuEssentials/host entry in Windows Credential Manager.
3. **Open terminal** starts an interactive session. Disconnect before running a tool. Select a tool, review its source, then choose **Run tool**. Each tool gets its own interactive SSH session. Enter sudo passwords only when prompted.

**Save password** is enabled by default. It remembers the last server address, port and username in your Windows profile and stores a successful password in Windows Credential Manager. Leave the password blank to reuse it. **Forget password** removes the selected account's saved password. Unchecking Save prevents new saves. Saved credentials can be accessed by other software running as your Windows user.

For agent keys, custom SSH config or multifactor prompts, launch UbuntuEssentials.exe with the --openssh argument for the original Windows OpenSSH dashboard and external console. This mode does not use saved credentials.

Server tools require Bash, mktemp, gzip and base64. Some tools install software, delete data or change SSH, network and disk configuration. Use backups and independent console access. Start with Show disk usage.

## Updates

Open **Updates**, set a trusted GitHub repository URL and branch, and choose **Save settings**. For private repositories use a fine-grained token with read-only Contents access. **Save token on this PC** stores it in Windows Credential Manager when you save settings. **Forget token** removes it.

Select **Check for updates** and then **Update** to install a newer version. Disconnect SSH first. The app checks windows/update.json and downloads windows/UbuntuEssentials.exe from the selected branch. The progress bar reaches 100% after size and SHA-256 verification. The app renames the old copy to a .previous file and starts the replacement. The hash detects corruption but cannot protect against a compromised repository. Only select a source you trust to run code on your PC.

## Build

From a clean checkout on Linux with Go 1.26, Bash, Python 3 and standard Ubuntu utilities, run `bash windows/build.sh`. It copies the root scripts into an ignored build folder, generates the icon resource, tests the shared logic and cross-compiles the executable and update manifest. For a release, increment version in update.go and commit the regenerated EXE and manifest together. Third-party notices are in notices/.

The Windows credential vault, WebView2 integration and executable replacement require Windows testing before production use.
