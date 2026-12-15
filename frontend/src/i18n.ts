// Minimal i18n: English is the default; the choice is kept in localStorage.
import { ref } from 'vue'

type Dict = Record<string, string>

const en: Dict = {
  // common
  'common.cancel': 'Cancel', 'common.close': 'Close', 'common.confirm': 'Confirm', 'common.save': 'Save', 'common.saved': 'Saved',
  'common.delete': 'Delete', 'common.deleted': 'Deleted', 'common.edit': 'Edit', 'common.create': 'Create', 'common.created': 'Created',
  'common.install': 'Install', 'common.start': 'Start', 'common.stop': 'Stop', 'common.restart': 'Restart', 'common.enable': 'Enable',
  'common.disable': 'Disable', 'common.logs': 'Logs', 'common.name': 'Name', 'common.user': 'User', 'common.size': 'Size',
  'common.status': 'Status', 'common.search': 'Search…', 'common.optional': 'Optional', 'common.done': 'Done', 'common.ok': 'OK',
  'common.apply': 'Apply', 'common.back': 'Back', 'common.all': 'All', 'common.typeToConfirm': 'Type {name} to confirm:',

  'state.active': 'Running', 'state.running': 'Running', 'state.inactive': 'Stopped', 'state.stopped': 'Stopped', 'state.failed': 'Failed',
  'state.activating': 'Starting', 'state.deactivating': 'Stopping', 'state.reloading': 'Reloading', 'state.success': 'Success',
  'state.exited': 'Exited', 'state.paused': 'Paused', 'state.created': 'Created', 'state.restarting': 'Restarting', 'state.dead': 'Dead',
  'state.enabled': 'Enabled', 'state.disabled': 'Disabled', 'state.partial': 'Partial', 'state.pending': 'Pending', 'state.unknown': 'Unknown',

  'theme.dark': 'Dark theme', 'theme.light': 'Light theme', 'theme.auto': 'System theme',

  // navigation
  'nav.dashboard': 'Dashboard', 'nav.apps': 'Applications', 'nav.sites': 'Websites', 'nav.databases': 'Databases', 'nav.docker': 'Docker',
  'nav.runtimes': 'Runtimes', 'nav.files': 'Files', 'nav.terminal': 'Terminal', 'nav.services': 'Services', 'nav.firewall': 'Firewall',
  'nav.cron': 'Cron jobs', 'nav.backups': 'Backups', 'nav.settings': 'Settings', 'nav.logout': 'Sign out',
  'nav.group.deploy': 'Deploy', 'nav.group.server': 'Server', 'nav.group.ops': 'Operations',

  // tasks
  'task.running': 'Running…', 'task.success': 'Completed successfully', 'task.failed': 'Failed', 'task.background': 'Run in background',
  'task.recent': 'Recent tasks', 'task.none': 'No tasks yet',

  // account
  'account.changePassword': 'Change password', 'account.currentPassword': 'Current password', 'account.newPassword': 'New password',
  'account.confirmPassword': 'Confirm new password', 'account.pwTooShort': 'Password must be at least 10 characters',
  'account.pwMismatch': 'Passwords do not match', 'account.pwChanged': 'Password changed. Other sessions were signed out.',
  'account.pwNote': 'Changing the password signs out every other session.',

  // login
  'login.username': 'Username', 'login.password': 'Password', 'login.submit': 'Sign in', 'login.code': 'Authentication code',
  'login.welcome': 'Welcome back', 'login.welcomeSub': 'Sign in to manage your server.',
  'login.twoFactor': 'Two-factor authentication', 'login.twoFactorSub': 'Enter the 6-digit code from your authenticator app.',
  'login.headline': 'Your server, beautifully under control.',
  'login.sub': 'Deploy apps, host websites, run databases and manage everything on your VPS from one fast, lightweight panel.',
  'login.f1': 'Git deploys for Node, Python, Go, Rust, PHP & more', 'login.f2': 'Websites with automatic HTTPS',
  'login.f3': 'MariaDB, PostgreSQL, Redis & Docker', 'login.f4': 'Privilege-separated and secure by default',

  // dashboard
  'dash.morning': 'Good morning, {name}', 'dash.afternoon': 'Good afternoon, {name}', 'dash.evening': 'Good evening, {name}',
  'dash.cpu': 'CPU', 'dash.memory': 'Memory', 'dash.disk': 'Disk', 'dash.load': 'Load', 'dash.noSwap': 'No swap configured',
  'dash.uptime': 'Uptime', 'dash.cpuMem': 'CPU & memory', 'dash.network': 'Network', 'dash.system': 'System',
  'dash.hostname': 'Hostname', 'dash.topProcesses': 'Top processes', 'dash.running': 'running', 'dash.configured': 'configured',
  'dash.enginesRunning': 'engines running', 'dash.notInstalled': 'Not installed', 'dash.jobs': 'jobs',

  // runtimes
  'runtime.node': 'Node.js', 'runtime.bun': 'Bun', 'runtime.deno': 'Deno', 'runtime.python': 'Python', 'runtime.go': 'Go',
  'runtime.rust': 'Rust', 'runtime.php': 'PHP', 'runtime.none': 'Binary / script',
  'rt.subtitle': 'Install multiple language versions side by side, isolated under /opt/t11n.', 'rt.managedBy': 'Managed by {b}',
  'rt.unavailable': 'This runtime manager is not installed.', 'rt.chooseVersion': 'Choose a version', 'rt.installedVersions': 'Installed versions',
  'rt.none': 'No version installed yet.', 'rt.useInShell': 'Use in a shell', 'rt.installed': '{v} installed', 'rt.removed': 'Version removed',
  'rt.uninstall': 'Uninstall', 'rt.uninstallTitle': 'Uninstall version', 'rt.uninstallConfirm': 'Uninstall {v}? Apps using it will stop working.',

  // apps
  'apps.subtitle': 'Long-running services deployed from Git or started from a command.', 'apps.new': 'New application',
  'apps.emptyTitle': 'No applications yet', 'apps.emptyDesc': 'Deploy a Node, Python, Go, Rust, PHP or Bun app from a Git repository. It runs as its own user under systemd with automatic restarts.',
  'apps.name': 'Name', 'apps.runtime': 'Runtime', 'apps.version': 'Version', 'apps.noVersions': 'No version installed',
  'apps.installRuntimeFirst': 'Install a version of this runtime first.', 'apps.source': 'Source', 'apps.sourceGit': 'Clone, build and deploy',
  'apps.manual': 'Manual', 'apps.sourceManual': 'Upload files yourself', 'apps.repo': 'Repository URL', 'apps.branch': 'Branch',
  'apps.repoHint': 'Private repositories: use the SSH URL (git@…) and add the deploy key shown on the app page.',
  'apps.build': 'Build command', 'apps.command': 'Start command', 'apps.port': 'Port',
  'apps.portHint': 'Exported as $PORT. Your app should listen on 127.0.0.1:$PORT and be exposed through a website.',
  'apps.limits': 'Resource limits', 'apps.limitsHint': 'Cap memory and CPU (recommended on small VPS).', 'apps.memory': 'Memory',
  'apps.cpu': 'CPU', 'apps.env': 'Environment variables', 'apps.create': 'Create', 'apps.createDeploy': 'Create & deploy',
  'apps.created': 'Application created', 'apps.deploy': 'Deploy', 'apps.tab.overview': 'Overview', 'apps.tab.deploys': 'Deployments',
  'apps.tab.logs': 'Logs', 'apps.tab.env': 'Environment', 'apps.tab.settings': 'Settings',
  'apps.done.start': 'Started', 'apps.done.stop': 'Stopped', 'apps.done.restart': 'Restarted',
  'apps.uptime': 'Running since', 'apps.restarts': 'Restarts', 'apps.autoRestart': 'Auto-restart on crash',
  'apps.limitOf': 'Limit {v}', 'apps.noLimit': 'No limit', 'apps.releases': 'Releases', 'apps.current': 'current',
  'apps.noReleases': 'No release yet. Click Deploy.', 'apps.manualHint': 'Put your files in {path}',
  'apps.rollback': 'Roll back', 'apps.rollbackTitle': 'Roll back', 'apps.rollbackConfirm': 'Switch to release {r} and restart?',
  'apps.rolledBack': 'Rolled back', 'apps.webhook': 'Deploy webhook',
  'apps.webhookHint': 'Add this URL as a push webhook (GitHub, GitLab, Gitea). Pushes to {branch} deploy automatically.',
  'apps.rotateTitle': 'New webhook URL', 'apps.rotateConfirm': 'The old URL stops working immediately.', 'apps.rotated': 'Webhook URL rotated',
  'apps.deployKey': 'Deploy key', 'apps.deployKeyHint': 'Add this public key as a read-only deploy key in your Git host.',
  'apps.showKey': 'Show deploy key', 'apps.domain': 'Domain', 'apps.domainHint': 'Expose the app on a domain with HTTPS through nginx.',
  'apps.addDomain': 'Add a website', 'apps.trigger': 'Trigger', 'apps.trig.manual': 'Manual', 'apps.trig.webhook': 'Webhook',
  'apps.trig.create': 'Create', 'apps.started': 'Started', 'apps.duration': 'Duration', 'apps.viewLog': 'View log',
  'apps.liveLogs': 'Live', 'apps.envHint': 'Saved to a root-only file and loaded by systemd. The app restarts after saving.',
  'apps.saveRestart': 'Save & restart', 'apps.saveDeploy': 'Save & deploy', 'apps.deleteTitle': 'Delete application',
  'apps.deleteHint': 'Stops the service and removes its configuration.', 'apps.deleteWarn': 'This cannot be undone.',
  'apps.purge': 'Also delete files, releases and the system user', 'apps.deleted': 'Application deleted',

  'env.add': 'Add variable', 'env.pasteHint': 'Tip: paste a whole .env file into a key field.',

  // sites
  'sites.subtitle': 'nginx virtual hosts with automatic Let’s Encrypt certificates.', 'sites.new': 'New website',
  'sites.nginxTitle': 'nginx is not installed', 'sites.nginxDesc': 'Websites are served by nginx. Install it to host domains, reverse proxies and PHP sites.',
  'sites.installNginx': 'Install nginx', 'sites.nginxInstalled': 'nginx installed', 'sites.emptyTitle': 'No websites yet',
  'sites.emptyDesc': 'Point a domain to this server, then create a website to proxy an app, serve static files or run PHP.',
  'sites.domain': 'Domain', 'sites.domains': 'Domains', 'sites.domainsHint': 'Press Enter after each domain. The first one is the primary.',
  'sites.typeLabel': 'Type', 'sites.type.proxy': 'Reverse proxy', 'sites.type.proxyDesc': 'Forward to an app port',
  'sites.type.static': 'Static', 'sites.type.staticDesc': 'HTML, SPA, assets', 'sites.type.php': 'PHP', 'sites.type.phpDesc': 'PHP-FPM pool per site',
  'sites.upstream': 'Upstream', 'sites.root': 'Document root', 'sites.phpVersion': 'PHP version',
  'sites.noPhp': 'No PHP version installed. Install one in Runtimes.', 'sites.name': 'Internal name', 'sites.nameAuto': 'Generated from the domain',
  'sites.ssl': 'HTTPS (Let’s Encrypt)', 'sites.sslHint': 'The domain must already point to this server.', 'sites.forceHttps': 'Redirect HTTP to HTTPS',
  'sites.maxBody': 'Max upload size', 'sites.saved': 'Website saved', 'sites.target': 'Target', 'sites.noSsl': 'HTTP only',
  'sites.certPending': 'No certificate', 'sites.certExpired': 'Expired', 'sites.certDays': 'Valid · {n} days', 'sites.issueCert': 'Issue certificate',
  'sites.certIssued': 'Certificate issued', 'sites.logs': 'Logs', 'sites.openFiles': 'Open in Files', 'sites.deleteTitle': 'Delete website',
  'sites.deleteConfirm': 'Delete {d}? The nginx configuration and certificate are removed.', 'sites.purge': 'Also delete the document root',
  'sites.deleted': 'Website deleted', 'sites.accessLog': 'Access log', 'sites.errorLog': 'Error log',

  // databases
  'db.subtitle': 'Install database engines and manage databases and users.', 'db.notInstalled': 'Not installed',
  'db.installed': '{e} installed', 'db.databases': 'Databases', 'db.users': 'Users', 'db.new': 'New database', 'db.owner': 'Owner',
  'db.backup': 'Back up now', 'db.dbName': 'Database name', 'db.user': 'Username', 'db.sameAsName': 'Same as database name',
  'db.autoPassword': 'Leave empty to generate', 'db.createdTitle': 'Database created',
  'db.createdHint': 'Save these credentials now — the password is not shown again.', 'db.connUrl': 'Connection URL',
  'db.dropTitle': 'Drop database', 'db.dropConfirm': 'Drop {n} and all of its data?', 'db.dropped': 'Database dropped',
  'db.dropUserTitle': 'Drop user', 'db.dropUserConfirm': 'Drop user {n}?', 'db.userDropped': 'User dropped',
  'db.resetPw': 'Reset password', 'db.resetTitle': 'Reset password', 'db.resetConfirm': 'Generate a new password for {n}?',
  'db.newPassword': 'New password', 'db.redisTitle': 'Redis is running', 'db.redisDesc': 'Redis listens on localhost only. Connect from your apps with:',

  // docker
  'docker.subtitle': 'Containers, Compose stacks and images.', 'docker.installTitle': 'Docker is not installed',
  'docker.installDesc': 'Install Docker Engine and the Compose plugin from the official repository.', 'docker.install': 'Install Docker',
  'docker.installed': 'Docker installed', 'docker.stoppedTitle': 'Docker is stopped', 'docker.stoppedDesc': 'Start the Docker service to manage containers.',
  'docker.containers': 'Containers', 'docker.stacks': 'Compose stacks', 'docker.images': 'Images', 'docker.runningOf': '{n} of {total} running',
  'docker.runContainer': 'Run container', 'docker.ports': 'Ports', 'docker.pause': 'Pause', 'docker.unpause': 'Resume',
  'docker.removeTitle': 'Remove container', 'docker.removeConfirm': 'Remove {n}? Its data is lost unless stored in a volume.',
  'docker.image': 'Image', 'docker.hostPort': 'Host', 'docker.containerPort': 'Container', 'docker.public': 'public',
  'docker.addPort': 'Add port', 'docker.volumes': 'Volumes', 'docker.addVolume': 'Add volume', 'docker.restart': 'Restart policy',
  'docker.run': 'Run', 'docker.started': 'Container started', 'docker.pull': 'Pull', 'docker.pulled': 'Image pulled',
  'docker.rmiTitle': 'Remove image', 'docker.repository': 'Repository', 'docker.stacksHint': 'Each stack lives in /srv/compose/<name>/compose.yaml.',
  'docker.newStack': 'New stack', 'docker.noStacks': 'No stacks yet', 'docker.noStacksDesc': 'Write a compose.yaml and bring it up with one click.',
  'docker.services': '{r}/{n} services running', 'docker.stackName': 'Stack name (e.g. monitoring)', 'docker.saveUp': 'Save & deploy',
  'docker.stackUp': 'Stack is up', 'docker.stackDeleteTitle': 'Remove stack', 'docker.stackDeleteConfirm': 'Stop {n} and delete its folder?',
  'docker.prune': 'Clean up', 'docker.pruneTitle': 'Clean up Docker', 'docker.pruneConfirm': 'Remove stopped containers, unused networks, dangling images and build cache?',
  'docker.pruned': 'Cleanup finished',

  // files
  'files.places': 'Places', 'files.shortcuts': 'Shortcuts', 'files.up': 'Up', 'files.editPath': 'Edit path', 'files.hidden': 'Show hidden files',
  'files.upload': 'Upload', 'files.newFolder': 'New folder', 'files.newFile': 'New file', 'files.selected': '{n} selected',
  'files.pasteN': 'Paste {n}', 'files.perm': 'Permissions', 'files.owner': 'Owner', 'files.modified': 'Modified',
  'files.summary': '{d} folders, {f} files', 'files.dropHint': 'Drop files anywhere to upload', 'files.dropHere': 'Drop to upload to {path}',
  'files.open': 'Open', 'files.edit': 'Edit', 'files.extract': 'Extract', 'files.download': 'Download', 'files.openTerminal': 'Open terminal here',
  'files.copy': 'Copy', 'files.cut': 'Cut', 'files.rename': 'Rename', 'files.duplicate': 'Duplicate', 'files.compress': 'Compress',
  'files.permissions': 'Permissions', 'files.calcSize': 'Calculate size', 'files.calculating': 'Calculating…', 'files.renamed': 'Renamed',
  'files.deleteTitle': 'Delete {n} item(s)?', 'files.copied': '{n} item(s) copied — open a folder and paste', 'files.cutDone': '{n} item(s) cut — open a folder and paste',
  'files.compressing': 'Compressing…', 'files.compressed': 'Archive created', 'files.extractTo': 'Extract to', 'files.extracting': 'Extracting…',
  'files.extracted': 'Extracted', 'files.nItems': '{n} item(s)', 'files.read': 'Read', 'files.write': 'Write', 'files.exec': 'Execute',
  'files.others': 'Others', 'files.group': 'Group', 'files.recursive': 'Apply to everything inside (recursive)',
  'files.saved': 'File saved', 'files.unsaved': 'You have unsaved changes.', 'files.unsavedTitle': 'Discard changes?', 'files.discard': 'Discard',
  'files.binary': 'Binary file — it cannot be edited here.', 'files.overwriteTitle': 'Replace existing files?', 'files.overwrite': 'Replace',
  'files.nFiles': '{n} files', 'files.uploaded': '{n} file(s) uploaded',

  // terminal
  'term.newTab': 'New tab', 'term.quick': 'Quick commands', 'term.paste': 'Paste', 'term.clear': 'Clear', 'term.reconnect': 'Reconnect',
  'term.fullscreen': 'Full screen', 'term.sendLine': 'Type a command and press Enter…', 'term.hint': 'Root shell · Ctrl+Shift+C / V to copy & paste',
  'term.exited': 'process exited with code {code}', 'term.disconnected': 'disconnected',
  'term.snip.disk': 'Disk usage', 'term.snip.mem': 'Memory', 'term.snip.ports': 'Listening ports', 'term.snip.services': 'Running services',
  'term.snip.failed': 'Failed services', 'term.snip.logs': 'Recent system log', 'term.snip.big': 'Largest folders', 'term.snip.update': 'Available updates',

  // services
  'svc.subtitle': 'systemd services, running processes and listening ports.', 'svc.services': 'Services', 'svc.processes': 'Processes',
  'svc.ports': 'Ports', 'svc.boot': 'On boot', 'svc.reload': 'Reload', 'svc.enable': 'Enable on boot', 'svc.disable': 'Disable on boot',
  'svc.confirmTitle': '{a} service?', 'svc.killTitle': 'Send signal', 'svc.kill': 'Send', 'svc.port': 'Port', 'svc.address': 'Address',
  'svc.public': 'public', 'svc.process': 'Process',

  // firewall
  'fw.subtitle': 'ufw rules. SSH and the panel port always stay open.', 'fw.installTitle': 'ufw is not installed',
  'fw.installDesc': 'Install ufw to control which ports are reachable from the internet.', 'fw.installed': 'ufw installed',
  'fw.activeTitle': 'Firewall is active', 'fw.inactiveTitle': 'Firewall is off', 'fw.policy': 'Default policy', 'fw.incoming': 'in',
  'fw.outgoing': 'out', 'fw.inactiveHint': 'Rules are kept but not enforced while the firewall is off.', 'fw.rules': 'Rules',
  'fw.addRule': 'Add rule', 'fw.enableTitle': 'Enable firewall', 'fw.enableConfirm': 'Incoming traffic will be denied except SSH ({ports}), HTTP/HTTPS, the panel and your rules.',
  'fw.enabled': 'Firewall enabled', 'fw.disableTitle': 'Disable firewall', 'fw.disableConfirm': 'Every port becomes reachable from the internet.',
  'fw.disable': 'Disable', 'fw.disabled': 'Firewall disabled', 'fw.added': 'Rule added', 'fw.deleteTitle': 'Delete rule', 'fw.to': 'Port',
  'fw.action': 'Action', 'fw.from': 'Source', 'fw.anywhere': 'Anywhere', 'fw.proto': 'Protocol', 'fw.fromHint': 'Any, or an IP / CIDR (203.0.113.0/24)',
  'fw.note': 'Comment',

  // cron
  'cron.subtitle': 'Scheduled commands, with logs and one-click runs.', 'cron.new': 'New job', 'cron.emptyTitle': 'No scheduled jobs',
  'cron.emptyDesc': 'Run scripts, cleanups and backups on a schedule. Output is logged to /var/log/t11n/cron.', 'cron.schedule': 'Schedule',
  'cron.command': 'Command', 'cron.runAs': 'Run as user', 'cron.enabled': 'Enabled', 'cron.namePh': 'Nightly cleanup', 'cron.runNow': 'Run now',
  'cron.deleteTitle': 'Delete job', 'cron.noLog': 'No output yet.', 'cron.fields': 'minute hour day month weekday',
  'cron.p.minute': 'Every minute', 'cron.p.5min': 'Every 5 minutes', 'cron.p.hourly': 'Hourly', 'cron.p.daily': 'Daily 03:00',
  'cron.p.weekly': 'Weekly (Sun)', 'cron.p.monthly': 'Monthly', 'cron.p.reboot': 'At boot', 'cron.dailyAt': 'Daily at {time}', 'cron.everyN': 'Every {n} minutes',

  // backups
  'backups.subtitle': 'Back up apps, websites and databases locally and to S3-compatible storage.', 'backups.new': 'Back up now',
  'backups.schedule': 'Schedule', 'backups.count': 'Backups', 'backups.used': 'Space used', 'backups.offsite': 'Off-site',
  'backups.notConfigured': 'Not configured', 'backups.local': 'Local backups', 'backups.schedules': 'Schedules', 'backups.s3': 'S3 storage',
  'backups.emptyTitle': 'No backups yet', 'backups.emptyDesc': 'Create one now or schedule automatic backups.', 'backups.target': 'Target',
  'backups.kindLabel': 'What to back up', 'backups.kind.app': 'Application', 'backups.kind.site': 'Website', 'backups.keep': 'Keep last',
  'backups.uploadS3': 'Upload to S3', 'backups.s3Off': 'Configure S3 storage to keep copies off the server.', 'backups.runNow': 'Back up now',
  'backups.created': 'Backup created', 'backups.scheduled': 'Backup scheduled', 'backups.restore': 'Restore', 'backups.restoreTitle': 'Restore backup',
  'backups.restoreConfirm': 'Restore {n} from {d}? Current data is replaced.', 'backups.restored': 'Restored', 'backups.deleteTitle': 'Delete backup',
  'backups.upload': 'Upload to S3', 'backups.uploaded': 'Uploaded', 'backups.noSchedules': 'No scheduled backups. Use “Schedule” to create one.',
  'backups.s3Hint': 'Works with AWS S3, Cloudflare R2, Backblaze B2, Wasabi, MinIO and other S3-compatible storage.',
  'backups.s3Enable': 'Enable off-site storage', 'backups.prefix': 'Path prefix', 'backups.secretKeep': 'Leave empty to keep the current key',
  'backups.test': 'Test connection', 'backups.s3ok': 'Connection works',

  // settings
  'settings.subtitle': 'Account security, panel access and updates.', 'settings.account': 'Account', 'settings.general': 'General',
  'settings.panel': 'Updates', 'settings.audit': 'Audit log', 'settings.totp': 'Two-factor authentication',
  'settings.totpHint': 'Require a code from an authenticator app (Google Authenticator, 1Password, Authy…) when signing in.',
  'settings.totpSetup': 'Set up 2FA', 'settings.totpDisable': 'Turn off', 'settings.totpOn': 'Two-factor authentication enabled',
  'settings.totpOff': 'Two-factor authentication disabled', 'settings.totpStep1': 'Scan the QR code with your authenticator app (or enter the key).',
  'settings.totpStep2': 'Enter the 6-digit code it shows.', 'settings.totpVerify': 'Verify & enable', 'settings.sessions': 'Sessions',
  'settings.sessionsHint': 'You have {n} active session(s).', 'settings.revokeOthers': 'Sign out other sessions', 'settings.revokeTitle': 'Sign out other sessions',
  'settings.revokeConfirm': 'Every other browser is signed out.', 'settings.revoked': 'Other sessions signed out', 'settings.acmeEmail': 'Let’s Encrypt email',
  'settings.acmeHint': 'Used for certificate expiry notices.', 'settings.access': 'Panel access', 'settings.panelUrl': 'Panel URL (keep it secret)',
  'settings.tlsOn': 'Enabled', 'settings.tlsOff': 'Disabled', 'settings.cliHint': 'Forgot the URL or password? On the server run',
  'settings.when': 'When', 'settings.action': 'Action', 'settings.target': 'Target',

  // update
  'update.title': 'Update panel', 'update.available': 'Update {v} available', 'update.checking': 'Checking for updates…',
  'update.latest': 'You are on the latest version.', 'update.now': 'Update to {v}', 'update.check': 'Check for updates',
  'update.releaseNotes': 'Release notes', 'update.confirm': 'Download {v}, verify its checksum and restart the panel? Apps and websites keep running.',
  'update.restarting': 'Updated — the panel is restarting…', 'update.hint': 'Updates are downloaded from GitHub releases and verified with SHA-256 before they are installed.',
}

const vi: Dict = {
  'common.cancel': 'Huỷ', 'common.close': 'Đóng', 'common.confirm': 'Xác nhận', 'common.save': 'Lưu', 'common.saved': 'Đã lưu',
  'common.delete': 'Xoá', 'common.deleted': 'Đã xoá', 'common.edit': 'Sửa', 'common.create': 'Tạo', 'common.created': 'Ngày tạo',
  'common.install': 'Cài đặt', 'common.start': 'Chạy', 'common.stop': 'Dừng', 'common.restart': 'Khởi động lại', 'common.enable': 'Bật',
  'common.disable': 'Tắt', 'common.logs': 'Nhật ký', 'common.name': 'Tên', 'common.user': 'Người dùng', 'common.size': 'Dung lượng',
  'common.status': 'Trạng thái', 'common.search': 'Tìm kiếm…', 'common.optional': 'Không bắt buộc', 'common.done': 'Xong', 'common.ok': 'OK',
  'common.apply': 'Áp dụng', 'common.back': 'Quay lại', 'common.all': 'Tất cả', 'common.typeToConfirm': 'Nhập {name} để xác nhận:',

  'state.active': 'Đang chạy', 'state.running': 'Đang chạy', 'state.inactive': 'Đã dừng', 'state.stopped': 'Đã dừng', 'state.failed': 'Lỗi',
  'state.activating': 'Đang khởi động', 'state.deactivating': 'Đang dừng', 'state.reloading': 'Đang tải lại', 'state.success': 'Thành công',
  'state.exited': 'Đã thoát', 'state.paused': 'Tạm dừng', 'state.created': 'Mới tạo', 'state.restarting': 'Đang khởi động lại', 'state.dead': 'Đã chết',
  'state.enabled': 'Đã bật', 'state.disabled': 'Đã tắt', 'state.partial': 'Một phần', 'state.pending': 'Đang chờ', 'state.unknown': 'Không rõ',

  'theme.dark': 'Giao diện tối', 'theme.light': 'Giao diện sáng', 'theme.auto': 'Theo hệ thống',

  'nav.dashboard': 'Tổng quan', 'nav.apps': 'Ứng dụng', 'nav.sites': 'Website', 'nav.databases': 'Cơ sở dữ liệu', 'nav.docker': 'Docker',
  'nav.runtimes': 'Runtimes', 'nav.files': 'Quản lý file', 'nav.terminal': 'Terminal', 'nav.services': 'Dịch vụ', 'nav.firewall': 'Tường lửa',
  'nav.cron': 'Tác vụ định kỳ', 'nav.backups': 'Sao lưu', 'nav.settings': 'Cài đặt', 'nav.logout': 'Đăng xuất',
  'nav.group.deploy': 'Triển khai', 'nav.group.server': 'Máy chủ', 'nav.group.ops': 'Vận hành',

  'task.running': 'Đang chạy…', 'task.success': 'Hoàn tất thành công', 'task.failed': 'Thất bại', 'task.background': 'Chạy nền',
  'task.recent': 'Tác vụ gần đây', 'task.none': 'Chưa có tác vụ',

  'account.changePassword': 'Đổi mật khẩu', 'account.currentPassword': 'Mật khẩu hiện tại', 'account.newPassword': 'Mật khẩu mới',
  'account.confirmPassword': 'Nhập lại mật khẩu mới', 'account.pwTooShort': 'Mật khẩu phải có ít nhất 10 ký tự',
  'account.pwMismatch': 'Mật khẩu nhập lại không khớp', 'account.pwChanged': 'Đã đổi mật khẩu. Các phiên khác đã bị đăng xuất.',
  'account.pwNote': 'Đổi mật khẩu sẽ đăng xuất mọi phiên đăng nhập khác.',

  'login.username': 'Tài khoản', 'login.password': 'Mật khẩu', 'login.submit': 'Đăng nhập', 'login.code': 'Mã xác thực',
  'login.welcome': 'Chào mừng trở lại', 'login.welcomeSub': 'Đăng nhập để quản lý máy chủ của bạn.',
  'login.twoFactor': 'Xác thực hai lớp', 'login.twoFactorSub': 'Nhập mã 6 số từ ứng dụng xác thực.',
  'login.headline': 'Máy chủ của bạn, gọn gàng trong tầm tay.',
  'login.sub': 'Triển khai ứng dụng, chạy website, cơ sở dữ liệu và quản lý mọi thứ trên VPS bằng một panel nhanh, nhẹ.',
  'login.f1': 'Deploy từ Git cho Node, Python, Go, Rust, PHP…', 'login.f2': 'Website với HTTPS tự động',
  'login.f3': 'MariaDB, PostgreSQL, Redis & Docker', 'login.f4': 'Tách quyền, bảo mật mặc định',

  'dash.morning': 'Chào buổi sáng, {name}', 'dash.afternoon': 'Chào buổi chiều, {name}', 'dash.evening': 'Chào buổi tối, {name}',
  'dash.cpu': 'CPU', 'dash.memory': 'Bộ nhớ', 'dash.disk': 'Ổ đĩa', 'dash.load': 'Tải', 'dash.noSwap': 'Chưa cấu hình swap',
  'dash.uptime': 'Thời gian chạy', 'dash.cpuMem': 'CPU & bộ nhớ', 'dash.network': 'Mạng', 'dash.system': 'Hệ thống',
  'dash.hostname': 'Tên máy', 'dash.topProcesses': 'Tiến trình nặng nhất', 'dash.running': 'đang chạy', 'dash.configured': 'đã cấu hình',
  'dash.enginesRunning': 'engine đang chạy', 'dash.notInstalled': 'Chưa cài', 'dash.jobs': 'tác vụ',

  'runtime.node': 'Node.js', 'runtime.bun': 'Bun', 'runtime.deno': 'Deno', 'runtime.python': 'Python', 'runtime.go': 'Go',
  'runtime.rust': 'Rust', 'runtime.php': 'PHP', 'runtime.none': 'Binary / script',
  'rt.subtitle': 'Cài nhiều phiên bản ngôn ngữ song song, tách biệt trong /opt/t11n.', 'rt.managedBy': 'Quản lý bởi {b}',
  'rt.unavailable': 'Trình quản lý runtime này chưa được cài.', 'rt.chooseVersion': 'Chọn phiên bản', 'rt.installedVersions': 'Phiên bản đã cài',
  'rt.none': 'Chưa cài phiên bản nào.', 'rt.useInShell': 'Dùng trong shell', 'rt.installed': 'Đã cài {v}', 'rt.removed': 'Đã gỡ phiên bản',
  'rt.uninstall': 'Gỡ cài đặt', 'rt.uninstallTitle': 'Gỡ phiên bản', 'rt.uninstallConfirm': 'Gỡ {v}? Các ứng dụng đang dùng sẽ ngừng hoạt động.',

  'apps.subtitle': 'Dịch vụ chạy lâu dài, deploy từ Git hoặc chạy bằng lệnh.', 'apps.new': 'Ứng dụng mới',
  'apps.emptyTitle': 'Chưa có ứng dụng', 'apps.emptyDesc': 'Deploy ứng dụng Node, Python, Go, Rust, PHP hoặc Bun từ Git. Mỗi app chạy bằng user riêng dưới systemd và tự khởi động lại khi lỗi.',
  'apps.name': 'Tên', 'apps.runtime': 'Runtime', 'apps.version': 'Phiên bản', 'apps.noVersions': 'Chưa cài phiên bản nào',
  'apps.installRuntimeFirst': 'Hãy cài một phiên bản của runtime này trước.', 'apps.source': 'Nguồn', 'apps.sourceGit': 'Clone, build và deploy',
  'apps.manual': 'Thủ công', 'apps.sourceManual': 'Tự tải file lên', 'apps.repo': 'URL repository', 'apps.branch': 'Nhánh',
  'apps.repoHint': 'Repo riêng tư: dùng URL SSH (git@…) và thêm deploy key hiển thị ở trang ứng dụng.',
  'apps.build': 'Lệnh build', 'apps.command': 'Lệnh chạy', 'apps.port': 'Cổng',
  'apps.portHint': 'Được truyền vào biến $PORT. Ứng dụng nên lắng nghe 127.0.0.1:$PORT và public qua Website.',
  'apps.limits': 'Giới hạn tài nguyên', 'apps.limitsHint': 'Giới hạn RAM và CPU (nên bật trên VPS nhỏ).', 'apps.memory': 'Bộ nhớ',
  'apps.cpu': 'CPU', 'apps.env': 'Biến môi trường', 'apps.create': 'Tạo', 'apps.createDeploy': 'Tạo & deploy',
  'apps.created': 'Đã tạo ứng dụng', 'apps.deploy': 'Deploy', 'apps.tab.overview': 'Tổng quan', 'apps.tab.deploys': 'Lịch sử deploy',
  'apps.tab.logs': 'Nhật ký', 'apps.tab.env': 'Biến môi trường', 'apps.tab.settings': 'Cấu hình',
  'apps.done.start': 'Đã chạy', 'apps.done.stop': 'Đã dừng', 'apps.done.restart': 'Đã khởi động lại',
  'apps.uptime': 'Chạy từ', 'apps.restarts': 'Số lần khởi động lại', 'apps.autoRestart': 'Tự khởi động lại khi lỗi',
  'apps.limitOf': 'Giới hạn {v}', 'apps.noLimit': 'Không giới hạn', 'apps.releases': 'Các bản phát hành', 'apps.current': 'hiện tại',
  'apps.noReleases': 'Chưa có bản nào. Bấm Deploy.', 'apps.manualHint': 'Đặt file của bạn vào {path}',
  'apps.rollback': 'Quay lại', 'apps.rollbackTitle': 'Quay lại bản cũ', 'apps.rollbackConfirm': 'Chuyển sang bản {r} và khởi động lại?',
  'apps.rolledBack': 'Đã quay lại', 'apps.webhook': 'Webhook deploy',
  'apps.webhookHint': 'Thêm URL này làm webhook push (GitHub, GitLab, Gitea). Mỗi lần push lên {branch} sẽ tự deploy.',
  'apps.rotateTitle': 'Tạo URL webhook mới', 'apps.rotateConfirm': 'URL cũ sẽ ngừng hoạt động ngay.', 'apps.rotated': 'Đã đổi URL webhook',
  'apps.deployKey': 'Deploy key', 'apps.deployKeyHint': 'Thêm public key này làm deploy key chỉ đọc trên Git host.',
  'apps.showKey': 'Xem deploy key', 'apps.domain': 'Tên miền', 'apps.domainHint': 'Public ứng dụng ra tên miền có HTTPS qua nginx.',
  'apps.addDomain': 'Thêm website', 'apps.trigger': 'Kích hoạt', 'apps.trig.manual': 'Thủ công', 'apps.trig.webhook': 'Webhook',
  'apps.trig.create': 'Khi tạo', 'apps.started': 'Bắt đầu', 'apps.duration': 'Thời gian', 'apps.viewLog': 'Xem log',
  'apps.liveLogs': 'Trực tiếp', 'apps.envHint': 'Lưu vào file chỉ root đọc được và nạp bởi systemd. Ứng dụng khởi động lại sau khi lưu.',
  'apps.saveRestart': 'Lưu & khởi động lại', 'apps.saveDeploy': 'Lưu & deploy', 'apps.deleteTitle': 'Xoá ứng dụng',
  'apps.deleteHint': 'Dừng dịch vụ và xoá cấu hình.', 'apps.deleteWarn': 'Thao tác này không thể hoàn tác.',
  'apps.purge': 'Xoá luôn file, các bản phát hành và user hệ thống', 'apps.deleted': 'Đã xoá ứng dụng',

  'env.add': 'Thêm biến', 'env.pasteHint': 'Mẹo: dán cả file .env vào một ô KEY.',

  'sites.subtitle': 'Virtual host nginx với chứng chỉ Let’s Encrypt tự động.', 'sites.new': 'Website mới',
  'sites.nginxTitle': 'Chưa cài nginx', 'sites.nginxDesc': 'Website được phục vụ bởi nginx. Cài nginx để chạy tên miền, reverse proxy và PHP.',
  'sites.installNginx': 'Cài nginx', 'sites.nginxInstalled': 'Đã cài nginx', 'sites.emptyTitle': 'Chưa có website',
  'sites.emptyDesc': 'Trỏ tên miền về máy chủ này, rồi tạo website để proxy ứng dụng, chạy file tĩnh hoặc PHP.',
  'sites.domain': 'Tên miền', 'sites.domains': 'Tên miền', 'sites.domainsHint': 'Nhấn Enter sau mỗi tên miền. Tên đầu tiên là tên chính.',
  'sites.typeLabel': 'Loại', 'sites.type.proxy': 'Reverse proxy', 'sites.type.proxyDesc': 'Chuyển tiếp tới cổng ứng dụng',
  'sites.type.static': 'Tĩnh', 'sites.type.staticDesc': 'HTML, SPA, assets', 'sites.type.php': 'PHP', 'sites.type.phpDesc': 'Pool PHP-FPM riêng',
  'sites.upstream': 'Upstream', 'sites.root': 'Thư mục gốc', 'sites.phpVersion': 'Phiên bản PHP',
  'sites.noPhp': 'Chưa cài PHP. Hãy cài trong Runtimes.', 'sites.name': 'Tên nội bộ', 'sites.nameAuto': 'Tự tạo từ tên miền',
  'sites.ssl': 'HTTPS (Let’s Encrypt)', 'sites.sslHint': 'Tên miền phải trỏ về máy chủ này trước.', 'sites.forceHttps': 'Chuyển HTTP sang HTTPS',
  'sites.maxBody': 'Dung lượng upload tối đa', 'sites.saved': 'Đã lưu website', 'sites.target': 'Đích', 'sites.noSsl': 'Chỉ HTTP',
  'sites.certPending': 'Chưa có chứng chỉ', 'sites.certExpired': 'Hết hạn', 'sites.certDays': 'Hợp lệ · {n} ngày', 'sites.issueCert': 'Cấp chứng chỉ',
  'sites.certIssued': 'Đã cấp chứng chỉ', 'sites.logs': 'Nhật ký', 'sites.openFiles': 'Mở trong Quản lý file', 'sites.deleteTitle': 'Xoá website',
  'sites.deleteConfirm': 'Xoá {d}? Cấu hình nginx và chứng chỉ sẽ bị xoá.', 'sites.purge': 'Xoá luôn thư mục gốc',
  'sites.deleted': 'Đã xoá website', 'sites.accessLog': 'Access log', 'sites.errorLog': 'Error log',

  'db.subtitle': 'Cài engine cơ sở dữ liệu, quản lý database và user.', 'db.notInstalled': 'Chưa cài',
  'db.installed': 'Đã cài {e}', 'db.databases': 'Database', 'db.users': 'User', 'db.new': 'Database mới', 'db.owner': 'Chủ sở hữu',
  'db.backup': 'Sao lưu ngay', 'db.dbName': 'Tên database', 'db.user': 'Tên user', 'db.sameAsName': 'Giống tên database',
  'db.autoPassword': 'Để trống để tự tạo', 'db.createdTitle': 'Đã tạo database',
  'db.createdHint': 'Hãy lưu thông tin này ngay — mật khẩu sẽ không hiển thị lại.', 'db.connUrl': 'Chuỗi kết nối',
  'db.dropTitle': 'Xoá database', 'db.dropConfirm': 'Xoá {n} cùng toàn bộ dữ liệu?', 'db.dropped': 'Đã xoá database',
  'db.dropUserTitle': 'Xoá user', 'db.dropUserConfirm': 'Xoá user {n}?', 'db.userDropped': 'Đã xoá user',
  'db.resetPw': 'Đặt lại mật khẩu', 'db.resetTitle': 'Đặt lại mật khẩu', 'db.resetConfirm': 'Tạo mật khẩu mới cho {n}?',
  'db.newPassword': 'Mật khẩu mới', 'db.redisTitle': 'Redis đang chạy', 'db.redisDesc': 'Redis chỉ lắng nghe localhost. Kết nối từ ứng dụng bằng:',

  'docker.subtitle': 'Container, Compose stack và image.', 'docker.installTitle': 'Chưa cài Docker',
  'docker.installDesc': 'Cài Docker Engine và plugin Compose từ kho chính thức.', 'docker.install': 'Cài Docker',
  'docker.installed': 'Đã cài Docker', 'docker.stoppedTitle': 'Docker đang dừng', 'docker.stoppedDesc': 'Khởi động Docker để quản lý container.',
  'docker.containers': 'Container', 'docker.stacks': 'Compose stack', 'docker.images': 'Image', 'docker.runningOf': '{n}/{total} đang chạy',
  'docker.runContainer': 'Chạy container', 'docker.ports': 'Cổng', 'docker.pause': 'Tạm dừng', 'docker.unpause': 'Tiếp tục',
  'docker.removeTitle': 'Xoá container', 'docker.removeConfirm': 'Xoá {n}? Dữ liệu sẽ mất nếu không lưu trong volume.',
  'docker.image': 'Image', 'docker.hostPort': 'Host', 'docker.containerPort': 'Container', 'docker.public': 'public',
  'docker.addPort': 'Thêm cổng', 'docker.volumes': 'Volume', 'docker.addVolume': 'Thêm volume', 'docker.restart': 'Chính sách khởi động lại',
  'docker.run': 'Chạy', 'docker.started': 'Đã chạy container', 'docker.pull': 'Tải về', 'docker.pulled': 'Đã tải image',
  'docker.rmiTitle': 'Xoá image', 'docker.repository': 'Repository', 'docker.stacksHint': 'Mỗi stack nằm ở /srv/compose/<tên>/compose.yaml.',
  'docker.newStack': 'Stack mới', 'docker.noStacks': 'Chưa có stack', 'docker.noStacksDesc': 'Viết compose.yaml và chạy chỉ với một cú bấm.',
  'docker.services': '{r}/{n} service đang chạy', 'docker.stackName': 'Tên stack (vd: monitoring)', 'docker.saveUp': 'Lưu & triển khai',
  'docker.stackUp': 'Stack đã chạy', 'docker.stackDeleteTitle': 'Xoá stack', 'docker.stackDeleteConfirm': 'Dừng {n} và xoá thư mục của nó?',
  'docker.prune': 'Dọn dẹp', 'docker.pruneTitle': 'Dọn dẹp Docker', 'docker.pruneConfirm': 'Xoá container đã dừng, network không dùng, image thừa và build cache?',
  'docker.pruned': 'Đã dọn dẹp xong',

  'files.places': 'Truy cập nhanh', 'files.shortcuts': 'Phím tắt', 'files.up': 'Lên trên', 'files.editPath': 'Sửa đường dẫn', 'files.hidden': 'Hiện file ẩn',
  'files.upload': 'Tải lên', 'files.newFolder': 'Thư mục mới', 'files.newFile': 'File mới', 'files.selected': 'Đã chọn {n}',
  'files.pasteN': 'Dán {n}', 'files.perm': 'Quyền', 'files.owner': 'Chủ sở hữu', 'files.modified': 'Sửa lúc',
  'files.summary': '{d} thư mục, {f} file', 'files.dropHint': 'Kéo thả file vào để tải lên', 'files.dropHere': 'Thả để tải lên {path}',
  'files.open': 'Mở', 'files.edit': 'Sửa', 'files.extract': 'Giải nén', 'files.download': 'Tải xuống', 'files.openTerminal': 'Mở terminal tại đây',
  'files.copy': 'Sao chép', 'files.cut': 'Cắt', 'files.rename': 'Đổi tên', 'files.duplicate': 'Nhân bản', 'files.compress': 'Nén',
  'files.permissions': 'Phân quyền', 'files.calcSize': 'Tính dung lượng', 'files.calculating': 'Đang tính…', 'files.renamed': 'Đã đổi tên',
  'files.deleteTitle': 'Xoá {n} mục?', 'files.copied': 'Đã sao chép {n} mục — mở thư mục đích rồi dán', 'files.cutDone': 'Đã cắt {n} mục — mở thư mục đích rồi dán',
  'files.compressing': 'Đang nén…', 'files.compressed': 'Đã tạo file nén', 'files.extractTo': 'Giải nén vào', 'files.extracting': 'Đang giải nén…',
  'files.extracted': 'Đã giải nén', 'files.nItems': '{n} mục', 'files.read': 'Đọc', 'files.write': 'Ghi', 'files.exec': 'Thực thi',
  'files.others': 'Khác', 'files.group': 'Nhóm', 'files.recursive': 'Áp dụng cho mọi thứ bên trong (đệ quy)',
  'files.saved': 'Đã lưu file', 'files.unsaved': 'Có thay đổi chưa lưu.', 'files.unsavedTitle': 'Bỏ thay đổi?', 'files.discard': 'Bỏ',
  'files.binary': 'File nhị phân — không thể sửa tại đây.', 'files.overwriteTitle': 'Ghi đè file đã có?', 'files.overwrite': 'Ghi đè',
  'files.nFiles': '{n} file', 'files.uploaded': 'Đã tải lên {n} file',

  'term.newTab': 'Tab mới', 'term.quick': 'Lệnh nhanh', 'term.paste': 'Dán', 'term.clear': 'Xoá màn hình', 'term.reconnect': 'Kết nối lại',
  'term.fullscreen': 'Toàn màn hình', 'term.sendLine': 'Gõ lệnh rồi nhấn Enter…', 'term.hint': 'Shell root · Ctrl+Shift+C / V để sao chép & dán',
  'term.exited': 'tiến trình đã thoát với mã {code}', 'term.disconnected': 'mất kết nối',
  'term.snip.disk': 'Dung lượng ổ đĩa', 'term.snip.mem': 'Bộ nhớ', 'term.snip.ports': 'Cổng đang mở', 'term.snip.services': 'Dịch vụ đang chạy',
  'term.snip.failed': 'Dịch vụ lỗi', 'term.snip.logs': 'Log hệ thống gần đây', 'term.snip.big': 'Thư mục lớn nhất', 'term.snip.update': 'Bản cập nhật có sẵn',

  'svc.subtitle': 'Dịch vụ systemd, tiến trình và cổng đang lắng nghe.', 'svc.services': 'Dịch vụ', 'svc.processes': 'Tiến trình',
  'svc.ports': 'Cổng', 'svc.boot': 'Khi khởi động', 'svc.reload': 'Tải lại', 'svc.enable': 'Bật khi khởi động', 'svc.disable': 'Tắt khi khởi động',
  'svc.confirmTitle': '{a} dịch vụ?', 'svc.killTitle': 'Gửi tín hiệu', 'svc.kill': 'Gửi', 'svc.port': 'Cổng', 'svc.address': 'Địa chỉ',
  'svc.public': 'public', 'svc.process': 'Tiến trình',

  'fw.subtitle': 'Luật ufw. SSH và cổng panel luôn được giữ mở.', 'fw.installTitle': 'Chưa cài ufw',
  'fw.installDesc': 'Cài ufw để kiểm soát cổng nào được truy cập từ internet.', 'fw.installed': 'Đã cài ufw',
  'fw.activeTitle': 'Tường lửa đang bật', 'fw.inactiveTitle': 'Tường lửa đang tắt', 'fw.policy': 'Chính sách mặc định', 'fw.incoming': 'vào',
  'fw.outgoing': 'ra', 'fw.inactiveHint': 'Các luật vẫn được giữ nhưng chưa có hiệu lực khi tường lửa tắt.', 'fw.rules': 'Luật',
  'fw.addRule': 'Thêm luật', 'fw.enableTitle': 'Bật tường lửa', 'fw.enableConfirm': 'Chặn mọi kết nối vào trừ SSH ({ports}), HTTP/HTTPS, panel và các luật của bạn.',
  'fw.enabled': 'Đã bật tường lửa', 'fw.disableTitle': 'Tắt tường lửa', 'fw.disableConfirm': 'Mọi cổng sẽ truy cập được từ internet.',
  'fw.disable': 'Tắt', 'fw.disabled': 'Đã tắt tường lửa', 'fw.added': 'Đã thêm luật', 'fw.deleteTitle': 'Xoá luật', 'fw.to': 'Cổng',
  'fw.action': 'Hành động', 'fw.from': 'Nguồn', 'fw.anywhere': 'Mọi nơi', 'fw.proto': 'Giao thức', 'fw.fromHint': 'Bỏ trống, hoặc IP / CIDR (203.0.113.0/24)',
  'fw.note': 'Ghi chú',

  'cron.subtitle': 'Lệnh chạy theo lịch, có nhật ký và chạy thử một chạm.', 'cron.new': 'Tác vụ mới', 'cron.emptyTitle': 'Chưa có tác vụ định kỳ',
  'cron.emptyDesc': 'Chạy script, dọn dẹp, sao lưu theo lịch. Kết quả ghi vào /var/log/t11n/cron.', 'cron.schedule': 'Lịch chạy',
  'cron.command': 'Lệnh', 'cron.runAs': 'Chạy với user', 'cron.enabled': 'Bật', 'cron.namePh': 'Dọn dẹp hằng đêm', 'cron.runNow': 'Chạy ngay',
  'cron.deleteTitle': 'Xoá tác vụ', 'cron.noLog': 'Chưa có output.', 'cron.fields': 'phút giờ ngày tháng thứ',
  'cron.p.minute': 'Mỗi phút', 'cron.p.5min': 'Mỗi 5 phút', 'cron.p.hourly': 'Mỗi giờ', 'cron.p.daily': 'Hằng ngày 03:00',
  'cron.p.weekly': 'Hằng tuần (CN)', 'cron.p.monthly': 'Hằng tháng', 'cron.p.reboot': 'Khi khởi động', 'cron.dailyAt': 'Hằng ngày lúc {time}', 'cron.everyN': 'Mỗi {n} phút',

  'backups.subtitle': 'Sao lưu ứng dụng, website và database ra máy và lên kho S3.', 'backups.new': 'Sao lưu ngay',
  'backups.schedule': 'Lên lịch', 'backups.count': 'Bản sao lưu', 'backups.used': 'Dung lượng', 'backups.offsite': 'Lưu ngoài',
  'backups.notConfigured': 'Chưa cấu hình', 'backups.local': 'Trên máy', 'backups.schedules': 'Lịch sao lưu', 'backups.s3': 'Kho S3',
  'backups.emptyTitle': 'Chưa có bản sao lưu', 'backups.emptyDesc': 'Tạo ngay hoặc lên lịch sao lưu tự động.', 'backups.target': 'Đối tượng',
  'backups.kindLabel': 'Sao lưu gì', 'backups.kind.app': 'Ứng dụng', 'backups.kind.site': 'Website', 'backups.keep': 'Giữ lại',
  'backups.uploadS3': 'Tải lên S3', 'backups.s3Off': 'Cấu hình kho S3 để giữ bản sao bên ngoài máy chủ.', 'backups.runNow': 'Sao lưu ngay',
  'backups.created': 'Đã tạo bản sao lưu', 'backups.scheduled': 'Đã lên lịch sao lưu', 'backups.restore': 'Khôi phục', 'backups.restoreTitle': 'Khôi phục bản sao lưu',
  'backups.restoreConfirm': 'Khôi phục {n} từ {d}? Dữ liệu hiện tại sẽ bị thay thế.', 'backups.restored': 'Đã khôi phục', 'backups.deleteTitle': 'Xoá bản sao lưu',
  'backups.upload': 'Tải lên S3', 'backups.uploaded': 'Đã tải lên', 'backups.noSchedules': 'Chưa có lịch. Bấm “Lên lịch” để tạo.',
  'backups.s3Hint': 'Hỗ trợ AWS S3, Cloudflare R2, Backblaze B2, Wasabi, MinIO và các kho tương thích S3.',
  'backups.s3Enable': 'Bật lưu trữ ngoài', 'backups.prefix': 'Tiền tố đường dẫn', 'backups.secretKeep': 'Để trống để giữ key hiện tại',
  'backups.test': 'Kiểm tra kết nối', 'backups.s3ok': 'Kết nối thành công',

  'settings.subtitle': 'Bảo mật tài khoản, truy cập panel và cập nhật.', 'settings.account': 'Tài khoản', 'settings.general': 'Chung',
  'settings.panel': 'Cập nhật', 'settings.audit': 'Nhật ký hoạt động', 'settings.totp': 'Xác thực hai lớp',
  'settings.totpHint': 'Yêu cầu mã từ ứng dụng xác thực (Google Authenticator, 1Password, Authy…) khi đăng nhập.',
  'settings.totpSetup': 'Thiết lập 2FA', 'settings.totpDisable': 'Tắt', 'settings.totpOn': 'Đã bật xác thực hai lớp',
  'settings.totpOff': 'Đã tắt xác thực hai lớp', 'settings.totpStep1': 'Quét mã QR bằng ứng dụng xác thực (hoặc nhập key).',
  'settings.totpStep2': 'Nhập mã 6 số mà ứng dụng hiển thị.', 'settings.totpVerify': 'Xác minh & bật', 'settings.sessions': 'Phiên đăng nhập',
  'settings.sessionsHint': 'Bạn đang có {n} phiên đăng nhập.', 'settings.revokeOthers': 'Đăng xuất các phiên khác', 'settings.revokeTitle': 'Đăng xuất các phiên khác',
  'settings.revokeConfirm': 'Mọi trình duyệt khác sẽ bị đăng xuất.', 'settings.revoked': 'Đã đăng xuất các phiên khác', 'settings.acmeEmail': 'Email Let’s Encrypt',
  'settings.acmeHint': 'Dùng để nhận thông báo chứng chỉ sắp hết hạn.', 'settings.access': 'Truy cập panel', 'settings.panelUrl': 'URL panel (giữ bí mật)',
  'settings.tlsOn': 'Đã bật', 'settings.tlsOff': 'Đã tắt', 'settings.cliHint': 'Quên URL hoặc mật khẩu? Trên máy chủ chạy',
  'settings.when': 'Thời gian', 'settings.action': 'Hành động', 'settings.target': 'Đối tượng',

  'update.title': 'Cập nhật panel', 'update.available': 'Có bản cập nhật {v}', 'update.checking': 'Đang kiểm tra cập nhật…',
  'update.latest': 'Bạn đang dùng phiên bản mới nhất.', 'update.now': 'Cập nhật lên {v}', 'update.check': 'Kiểm tra cập nhật',
  'update.releaseNotes': 'Ghi chú phát hành', 'update.confirm': 'Tải {v}, kiểm tra checksum và khởi động lại panel? Ứng dụng và website vẫn chạy bình thường.',
  'update.restarting': 'Đã cập nhật — panel đang khởi động lại…', 'update.hint': 'Bản cập nhật được tải từ GitHub releases và kiểm tra SHA-256 trước khi cài.',
}

const dicts: Record<string, Dict> = { en, vi }

export const locales = [
  { value: 'en', label: 'English' },
  { value: 'vi', label: 'Tiếng Việt' },
]

const saved = localStorage.getItem('t11n.locale')
export const locale = ref<string>(saved && dicts[saved] ? saved : 'en')
document.documentElement.lang = locale.value

export function setLocale(l: string) {
  if (!dicts[l]) return
  locale.value = l
  localStorage.setItem('t11n.locale', l)
  document.documentElement.lang = l
}

/** Translate key; {param} placeholders are replaced. Falls back to English, then to fallback/key. */
export function t(key: string, params: Record<string, string | number> = {}, fallback?: string): string {
  const s = dicts[locale.value]?.[key] ?? en[key] ?? fallback ?? key
  return s.replace(/\{(\w+)\}/g, (_, k: string) => (k in params ? String(params[k]) : `{${k}}`))
}
