package main

import (
	"runtime"
	"strings"
)

const (
	windowWidth  = 1200
	windowHeight = 800
)

func getInitScript(ua string) string {
	clientPlatform := "macOS"
	clientPlatformVersion := "15.0.0"
	clientArch := "arm"
	if runtime.GOOS == "windows" {
		clientPlatform = "Windows"
		clientPlatformVersion = "10.0.0"
		clientArch = "x86"
	} else if runtime.GOOS == "linux" {
		clientPlatform = "Linux"
		clientPlatformVersion = "6.8.0"
		clientArch = "x86"
	}

	script := `(function() {
		if (window.top !== window) return;
		// --- Safe storage -------------------------------------------------
		// localStorage throws (SecurityError) instead of returning null when
		// the engine denies storage: WebView2 does this in InPrivate mode and
		// when the profile directory is read-only. Unguarded calls used to
		// abort the whole injected script, which took the Settings control and
		// every keyboard shortcut down with it. All reads/writes go through
		// here so a denied store degrades to "preference not persisted".
		var waMemoryStore = {};
		function storageGet(key) {
			try {
				var v = localStorage.getItem(key);
				if (v !== null) return v;
			} catch (e) {
				waNoteRecoverable('storage-get', e);
			}
			return Object.prototype.hasOwnProperty.call(waMemoryStore, key) ? waMemoryStore[key] : null;
		}
		function storageSet(key, value) {
			waMemoryStore[key] = String(value);
			try {
				localStorage.setItem(key, String(value));
			} catch (e) {
				waNoteRecoverable('storage-set', e);
			}
		}
		function storageRemove(key) {
			delete waMemoryStore[key];
			try {
				localStorage.removeItem(key);
			} catch (e) {
				waNoteRecoverable('storage-remove', e);
			}
		}

		// --- Page-side diagnostics ---------------------------------------
		// Reports what the injected features actually did (drag & drop, document
		// preview, account switch) to the native debug log. The native side
		// ignores it unless diagnostics are enabled, so this stays a cheap call
		// in normal use and needs no round trip.
		function waDiag(kind, detail) {
			try {
				if (window.waDiagNative) window.waDiagNative(String(kind), String(detail == null ? '' : detail).slice(0, 300));
			} catch (e) {}
		}

		// --- Recoverable-failure log --------------------------------------
		// Non-fatal problems are recorded instead of thrown so one degraded
		// feature never disables the rest of the injected script. Bounded, and
		// surfaced by the in-app diagnostics panel.
		var waRecoverable = [];
		function waNoteRecoverable(where, err) {
			try {
				waRecoverable.push(where + ': ' + String((err && err.message) || err));
				if (waRecoverable.length > 25) waRecoverable.shift();
			} catch (e) {}
		}
		window.__waRecoverable = function() { return waRecoverable.slice(); };

		// Runs a module so that a failure inside it cannot stop later modules.
		// Each IIFE below is independent; without this an early throw (a WebView2
		// API difference, a denied storage read) removes every enhancement
		// defined after it.
		function waRunModule(name, fn) {
			try {
				return fn();
			} catch (e) {
				waNoteRecoverable(name, e);
				return undefined;
			}
		}

		// Go-side platform constant — more reliable than navigator.platform which is
		// deprecated in Chrome 93+ and may return "" in newer WebView2 builds.
		var __WA_GOOS = '` + runtime.GOOS + `';


	try {
		// UserAgent and platform override to Google Chrome
		Object.defineProperty(navigator, 'userAgent', {
			get: () => '` + ua + `'
		});
		Object.defineProperty(navigator, 'appVersion', {
			get: () => '` + ua + `'
		});
		Object.defineProperty(navigator, 'vendor', {
			get: () => 'Google Inc.'
		});

		// Emulate window.chrome
		if (!window.chrome) {
			window.chrome = {
				app: { isInstalled: false },
				runtime: {}
			};
		}

		// Remove Safari-specific markers
		try {
			delete window.safari;
		} catch (e) {}

		// NOTE (v1.5.9): a <meta> Content-Security-Policy allowlist was tried in
		// v1.5.8 and REVERTED — WhatsApp Web loads its boot bundles from Meta
		// CDN hosts outside any maintainable allowlist, so the policy blocked
		// boot and left the app stuck on the splash screen. Do not re-add a
		// meta CSP without a report-only phase first.

		// WhatsApp's virtualized lists can emit hundreds of DOM mutations while the
		// user scrolls. Our enhancements are non-critical during that gesture, so
		// defer them briefly instead of competing with WebKit's renderer. This is
		// deliberately a shared gate: observers keep their correctness but never
		// create a second rendering workload during fast scrolling.
		var waBackgroundWorkBusyUntil = 0;
		function markBackgroundWorkBusy() {
			waBackgroundWorkBusyUntil = Date.now() + 350;
		}
		window.addEventListener('scroll', markBackgroundWorkBusy, { passive: true, capture: true });
		window.addEventListener('wheel', markBackgroundWorkBusy, { passive: true, capture: true });
		window.addEventListener('touchmove', markBackgroundWorkBusy, { passive: true, capture: true });
		function shouldPauseBackgroundWork() {
			return document.hidden === true || Date.now() < waBackgroundWorkBusyUntil;
		}

		waRunModule('mac-visuals', function() {
			if (__WA_GOOS !== 'darwin' || window.top !== window) return;
			var generation = 0;
			function refresh() {
				if (!window.lightVisualsNative || !document.head) return;
				var current = ++generation;
				window.lightVisualsNative().then(function(light) {
					if (current !== generation) return;
					var style = document.getElementById('wa-light-visuals');
					if (!light) { if (style) style.remove(); return; }
					if (style) return;
					style = document.createElement('style');
					style.id = 'wa-light-visuals';
					style.textContent = '#main [data-asset-chat-background], #main [data-testid="conversation-background"], #main .copyable-area > [aria-hidden="true"][data-asset-chat-background] { background-image:none!important; -webkit-mask-image:none!important; mask-image:none!important; opacity:0!important }' +
						'#pane-side [role="row"], #main .message-in, #main .message-out { transition:none!important; animation-duration:1ms!important }';
					document.head.appendChild(style);
				}).catch(function() {});
			}
			window.addEventListener('wa-power-change', refresh);
			window.addEventListener('load', refresh, {once:true});
			document.addEventListener('DOMContentLoaded', refresh, {once:true});
			refresh();
		});

		// Emulate navigator.userAgentData (User-Agent Client Hints)
		if (!navigator.userAgentData) {
			Object.defineProperty(navigator, 'userAgentData', {
				get: () => ({
					brands: [
						{ brand: 'Not(A:Brand', version: '99' },
						{ brand: 'Google Chrome', version: '133' },
						{ brand: 'Chromium', version: '133' }
					],
					mobile: false,
					platform: '` + clientPlatform + `',
					getHighEntropyValues: function() {
						return Promise.resolve({
							architecture: '` + clientArch + `',
							bitness: '64',
							brands: [
								{ brand: 'Not(A:Brand', version: '99' },
								{ brand: 'Google Chrome', version: '133' },
								{ brand: 'Chromium', version: '133' }
							],
							fullVersionList: [
								{ brand: 'Not(A:Brand', version: '99.0.0.0' },
								{ brand: 'Google Chrome', version: '133.0.0.0' },
								{ brand: 'Chromium', version: '133.0.0.0' }
							],
							mobile: false,
							model: '',
							platform: '` + clientPlatform + `',
							platformVersion: '` + clientPlatformVersion + `',
							uaFullVersion: '133.0.0.0'
						});
					}
				})
			});
		}

		// Keep WKWebView's real PDF capability untouched. Advertising Chrome's
		// PDF plugin makes WhatsApp open a viewer that WKWebView cannot render.

		// Native Notification Polyfill & ServiceWorker Notification Interceptor
		waRunModule('notifications', function() {
			var notificationsEnabled = true;
			var notificationsStateReady = false;
			window.isNotificationsEnabled = function() {
				return notificationsStateReady && notificationsEnabled;
			};
			window.setNotificationsEnabled = function(enabled) {
				enabled = !!enabled;
				if (!window.setNotificationsEnabledNative) {
					notificationsEnabled = enabled;
					notificationsStateReady = true;
					return Promise.resolve(notificationsEnabled);
				}
				return Promise.resolve(window.setNotificationsEnabledNative(enabled)).then(function(saved) {
					notificationsEnabled = !!saved;
					notificationsStateReady = true;
					return notificationsEnabled;
				});
			};
			window.refreshNotificationsEnabled = function() {
				if (!window.getNotificationsEnabledNative) {
					notificationsStateReady = true;
					return Promise.resolve(notificationsEnabled);
				}
				return Promise.resolve(window.getNotificationsEnabledNative()).then(function(saved) {
					notificationsEnabled = !!saved;
					notificationsStateReady = true;
					return notificationsEnabled;
				}).catch(function() {
					notificationsStateReady = true;
					return notificationsEnabled;
				});
			};
			window.refreshNotificationsEnabled();

			var lastNotice = '';
			var lastNoticeTime = 0;
			// Route a click only to the original page's Notification object.
			var noticeTargets = new Map();
			window.waActivateNotice = function(token) {
				var target = noticeTargets.get(token);
				if (!target) return;
				noticeTargets.delete(token);
				var event = new Event('click');
				if (typeof target.onclick === 'function') target.onclick(event);
				target.dispatchEvent(event);
			};
			function dispatchNativeNotification(title, options, target) {
				options = options || {};
				var body = options.body || '';
				if (notificationsStateReady && notificationsEnabled && window.sendNativeNotification) {
					var key = JSON.stringify([title, body, options.tag]);
					var now = Date.now();
					if (key === lastNotice && now - lastNoticeTime < 1200) return;
					lastNotice = key;
					lastNoticeTime = now;
					if (window.isPrivacyModeActive && window.isPrivacyModeActive()) {
						title = 'WhatsApp Desk';
						body = 'New message';
					}
					if (target && window.sendChatNotificationNative && window.crypto && window.crypto.getRandomValues) {
						var token = Array.from(window.crypto.getRandomValues(new Uint32Array(4))).join('');
						noticeTargets.set(token, target);
						if (noticeTargets.size > 32) noticeTargets.delete(noticeTargets.keys().next().value);
						target.close = function() { noticeTargets.delete(token); };
						window.sendChatNotificationNative(title, body, token);
					} else {
						window.sendNativeNotification(title, body);
					}
				}
			}

			window.Notification = function(title, options) {
				options = options || {};
				var events = new EventTarget();
				this.addEventListener = events.addEventListener.bind(events);
				this.removeEventListener = events.removeEventListener.bind(events);
				this.dispatchEvent = events.dispatchEvent.bind(events);
				this.close = function() {};
				dispatchNativeNotification(title, options, this);
				this.title = title;
				this.body = options.body || '';
				this.onclick = null;
				this.onclose = null;
				this.onerror = null;
				this.onshow = null;
			};
			window.Notification.permission = 'granted';
			window.Notification.maxActions = 2;
			window.Notification.requestPermission = function(callback) {
				var p = Promise.resolve('granted');
				if (typeof callback === 'function') {
					callback('granted');
				}
				return p;
			};

			try {
				if (typeof ServiceWorkerRegistration !== 'undefined' && ServiceWorkerRegistration.prototype) {
					ServiceWorkerRegistration.prototype.showNotification = function(title, options) {
						dispatchNativeNotification(title, options);
						return Promise.resolve();
					};
				}
			} catch (e) {}
		});

		// Robust HTML5 Media Autoplay & Inline Playback Support for Status/Stories and Videos
		waRunModule('media-playback', function() {
			if (!window.HTMLMediaElement) return;

			function prepareMedia(el) {
				if (!el || el.__wa_media_ready) return;
				el.__wa_media_ready = true;
				if (el.tagName === 'VIDEO') {
					el.setAttribute('playsinline', '');
					el.setAttribute('webkit-playsinline', '');
					el.setAttribute('x5-playsinline', '');
				}
				if (!el.getAttribute('preload')) {
					el.setAttribute('preload', 'metadata');
				}
			}

			var origPlay = HTMLMediaElement.prototype.play;
			HTMLMediaElement.prototype.play = function() {
				var self = this;
				prepareMedia(self);
				var res = origPlay.apply(this, arguments);
				if (res && typeof res.catch === 'function') {
					return res.catch(function(err) {
						// When WebKit blocks unmuted autoplay, mute the media and retry playback
						if (err && (err.name === 'NotAllowedError' || err.name === 'AbortError')) {
							self.muted = true;
							return origPlay.apply(self);
						}
						return Promise.reject(err);
					});
				}
				return res;
			};

			// Automatically prepare video/audio elements injected into DOM. WhatsApp's
			// virtualized chat list mutates frequently, so queue only newly-added
			// subtrees and process them once per animation frame. Rescanning the entire
			// document on every busy frame makes scrolling unnecessarily expensive.
			if (window.MutationObserver) {
				var mediaScanScheduled = false;
				var pendingMediaRoots = [];
				function queueMediaRoot(node) {
					if (!node || node.nodeType !== 1 || pendingMediaRoots.length >= 24) return;
					try {
						if ((node.matches && node.matches('video, audio')) ||
							(node.querySelector && node.querySelector('video, audio'))) {
							pendingMediaRoots.push(node);
						}
					} catch (e) {}
				}
				function scanForUnpreparedMedia() {
					mediaScanScheduled = false;
					var roots = pendingMediaRoots.splice(0, pendingMediaRoots.length);
					if (shouldPauseBackgroundWork()) return;
					for (var r = 0; r < roots.length; r++) {
						var root = roots[r];
						if (root.matches && root.matches('video, audio')) prepareMedia(root);
						if (!root.querySelectorAll) continue;
						var list = root.querySelectorAll('video, audio');
						for (var l = 0; l < list.length; l++) prepareMedia(list[l]);
					}
				}
				function scheduleMediaScan() {
					if (mediaScanScheduled || pendingMediaRoots.length === 0) return;
					mediaScanScheduled = true;
					requestAnimationFrame(scanForUnpreparedMedia);
				}
				var mediaObserver = new MutationObserver(function(mutations) {
					if (shouldPauseBackgroundWork()) return;
					for (var m = 0; m < mutations.length; m++) {
						var added = mutations[m].addedNodes;
						for (var n = 0; n < added.length; n++) queueMediaRoot(added[n]);
					}
					scheduleMediaScan();
				});
				var targetNode = document.documentElement || document.body || document;
				if (targetNode && targetNode.nodeType) {
					try {
						mediaObserver.observe(targetNode, { childList: true, subtree: true });
						queueMediaRoot(targetNode);
						scheduleMediaScan();
					} catch (e) {}
				} else {
					document.addEventListener('DOMContentLoaded', function() {
						var root = document.body || document.documentElement || document;
						if (root && root.nodeType) {
							try {
								mediaObserver.observe(root, { childList: true, subtree: true });
								queueMediaRoot(root);
								scheduleMediaScan();
							} catch (e) {}
						}
					});
				}
			}
		});

		function isDocumentFileName(name) {
			if (!name) return false;
			var ext = name.toLowerCase();
			return ext.endsWith('.pdf') || ext.endsWith('.doc') || ext.endsWith('.docx') ||
				   ext.endsWith('.xls') || ext.endsWith('.xlsx') || ext.endsWith('.ppt') ||
				   ext.endsWith('.pptx') || ext.endsWith('.txt') || ext.endsWith('.csv') ||
				   ext.endsWith('.rtf');
		}

		function cleanDownloadFilename(name) {
			if (!name) return '';
			try {
				var clean = String(name).split(/[\\/]/).pop().trim();
				clean = clean.replace(/[\u0000-\u001f]/g, '');
				return clean;
			} catch (e) {
				return '';
			}
		}

		// Escape a string for interpolation into innerHTML or an HTML
		// attribute. Filenames and paths here originate from chat content
		// (extractDocumentName) or release metadata, so they must never be
		// concatenated raw: a name like '"><img src=x onerror=...>x.pdf'
		// would otherwise execute in the privileged page context that can
		// reach every native bridge. Valid names render identically.
		function escapeHtml(s) {
			return String(s == null ? '' : s).replace(/[&<>"']/g, function(c) {
				return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c];
			});
		}

		// XLSX.utils.sheet_to_html escapes cell text but writes the raw value
		// into a data-v attribute, so a cell whose value is '"><img src=x
		// onerror=...>' closes the attribute early and injects live markup --
		// reachable from any spreadsheet sent in a chat. Parse the generated
		// markup inside an inert <template> (its content is a separate document
		// fragment, so images do not load and handlers never fire) and drop
		// every attribute we do not control, leaving cell content as text only.
		function sanitizeSheetHtml(html) {
			var tpl = document.createElement('template');
			tpl.innerHTML = String(html == null ? '' : html);
			// Elements a spreadsheet cell must never be able to introduce. The
			// attribute pass below already strips on* handlers and src/href, but
			// leaving an inert <img>/<iframe> behind would still be a rendering
			// artifact, so remove them outright.
			var banned = tpl.content.querySelectorAll('script,style,img,svg,iframe,frame,object,embed,link,meta,base,form,input,button,textarea,select,audio,video,source,track,math,template');
			for (var b = banned.length - 1; b >= 0; b--) {
				if (banned[b].parentNode) banned[b].parentNode.removeChild(banned[b]);
			}
			var nodes = tpl.content.querySelectorAll('*');
			for (var i = 0; i < nodes.length; i++) {
				var attrs = nodes[i].attributes;
				for (var a = attrs.length - 1; a >= 0; a--) {
					var name = attrs[a].name.toLowerCase();
					if (name === 'id' || name === 'colspan' || name === 'rowspan') continue;
					nodes[i].removeAttribute(attrs[a].name);
				}
			}
			return tpl.innerHTML;
		}

		function isPlaceholderDownloadFilename(name) {
			var clean = cleanDownloadFilename(name).toLowerCase();
			if (!clean) return true;
			var stem = clean.replace(/\.[^.]+$/, '').replace(/\s*\(\d+\)$/, '').trim();
			return ['document', 'download', 'file', 'attachment', 'whatsapp_file', 'whatsapp_media'].indexOf(stem) !== -1;
		}

		function filenameFromContentDisposition(header) {
			if (!header) return '';
			try {
				var encoded = header.match(/filename\*\s*=\s*[^']*''([^;]+)/i);
				if (encoded && encoded[1]) return cleanDownloadFilename(decodeURIComponent(encoded[1].replace(/^\"|\"$/g, '')));
				var plain = header.match(/filename\s*=\s*(?:\"([^\"]+)\"|([^;]+))/i);
				return cleanDownloadFilename(plain ? (plain[1] || plain[2]) : '');
			} catch (e) {
				return '';
			}
		}

		function resolveDownloadFilename(filename, contentDisposition) {
			var fallbackDoc = isRecentPDFIntent() ? lastClickedDocName : '';
			var candidates = [filenameFromContentDisposition(contentDisposition), filename, fallbackDoc];
			for (var i = 0; i < candidates.length; i++) {
				var candidate = cleanDownloadFilename(candidates[i]);
				if (candidate && !isPlaceholderDownloadFilename(candidate)) return candidate;
			}
			for (var j = 0; j < candidates.length; j++) {
				var fallback = cleanDownloadFilename(candidates[j]);
				if (fallback) return fallback;
			}
			return 'whatsapp_file';
		}

		// Dismiss WhatsApp Web's internal stuck viewer overlay
		function dismissStuckViewer() {
			var attempts = 0;
			// Bounded and gentle on purpose. This used to hammer WhatsApp's
			// viewer for 2.4s (30 rounds of 80ms), clicking close buttons and
			// dispatching synthetic Escape events - which fought the page and
			// helped turn a re-opened document into a preview loop. Eight
			// rounds is plenty for the overlay to mount, and nothing is sent
			// when there is no viewer to dismiss.
			var maxAttempts = 8;
			var dismissTimer = setInterval(function() {
				attempts++;
				if (attempts > maxAttempts) {
					clearInterval(dismissTimer);
					return;
				}
				var viewer = document.querySelector('[data-testid="media-viewer"], [data-animate-media-viewer="true"]');
				if (!viewer) {
					if (attempts > 3) clearInterval(dismissTimer);
					return;
				}
				var closeSelectors = [
					'button[data-testid="x-viewer"]',
					'[data-testid="x-viewer"]',
					'[data-icon="x-viewer"]',
					'[data-icon="x"]',
					'[data-icon="back"]',
					'button[aria-label*="Close" i]',
					'button[aria-label*="Tutup" i]',
					'[role="button"][aria-label*="Close" i]',
					'[role="button"][aria-label*="Tutup" i]',
					'button[title*="Close" i]',
					'button[title*="Tutup" i]',
					'[data-testid="btn-close"]',
					'[data-testid="media-viewer-close"]'
				];
				var closed = false;
				for (var i = 0; i < closeSelectors.length; i++) {
					try {
						var el = viewer.querySelector(closeSelectors[i]) || document.querySelector(closeSelectors[i]);
						if (el) {
							var btn = (el.closest && el.closest('button, [role="button"]')) || el;
							btn.click();
							closed = true;
							break;
						}
					} catch (e) {}
				}
				// Dispatch synthetic Escape tagged so our preview modal ignores it
				var escEvt = new KeyboardEvent('keydown', { key: 'Escape', code: 'Escape', keyCode: 27, which: 27, bubbles: true, cancelable: true });
				escEvt._waViewerDismiss = true;
				try {
					viewer.dispatchEvent(escEvt);
					var app = document.getElementById('app');
					if (app) app.dispatchEvent(escEvt);
				} catch (e) {}

				if (closed || attempts > 6) {
					viewer.style.display = 'none';
					clearInterval(dismissTimer);
				}
			}, 80);
		}
		window.dismissStuckViewer = dismissStuckViewer;

		// Track clicked document filenames with robust regex matching
		var lastClickedDocName = '';
		var lastDocumentIntentAt = 0;
		// Loop guard state for the automatic document preview: the same
		// document is only auto-previewed once per cooldown window, so a
		// re-created blob cannot reopen the viewer in a loop.
		var lastDocPreviewName = '';
		var lastDocPreviewAt = 0;
		var docPreviewCooldownMs = 8000;
		function extractDocumentName(el) {
			if (!el || typeof el.closest !== 'function') return '';
			// NEVER extract document names from inside the media viewer, modal dialogs, or top toolbars
			if (el.closest('[data-testid="media-viewer"]') ||
			    el.closest('#wa-doc-modal-overlay') ||
			    el.closest('[role="toolbar"]') ||
			    el.closest('header')) {
				return '';
			}

			// Only search within a chat message container / row / bubble
			var msgContainer = el.closest('[data-testid*="msg-container"], [role="row"], div[data-id], .message-in, .message-out');
			if (!msgContainer) return '';

			var node = el;
			while (node && node !== msgContainer.parentElement && node !== document.body) {
				var title = node.getAttribute && (node.getAttribute('title') || node.getAttribute('aria-label') || '');
				var titleMatch = title && title.match(/([^\n\r<>]{1,180}\.(pdf|docx?|xlsx?|pptx?|txt|csv|rtf))\b/i);
				if (titleMatch && titleMatch[1]) return titleMatch[1].trim();

				// Check text only on leaf-ish nodes to prevent matching unrelated long container text
				if (!node.children || node.children.length < 5) {
					var text = (node.innerText || '').trim();
					if (text.length > 0 && text.length < 250) {
						var textMatch = text.match(/([^\n\r<>]{1,180}\.(pdf|docx?|xlsx?|pptx?|txt|csv|rtf))\b/i);
						if (textMatch && textMatch[1]) return textMatch[1].trim();
					}
				}
				if (node === msgContainer) break;
				node = node.parentElement;
			}
			return '';
		}
		function isRecentPDFIntent() {
			return !!lastClickedDocName && isDocumentFileName(lastClickedDocName) &&
				(Date.now() - lastDocumentIntentAt) < 20000;
		}
		document.addEventListener('click', function(e) {
			var name = extractDocumentName(e.target);
			if (name) {
				lastClickedDocName = name;
				lastDocumentIntentAt = Date.now();
				// An explicit click is fresh intent: clear the loop guard so the
				// same document can be previewed again on purpose.
				lastDocPreviewName = '';
				lastDocPreviewAt = 0;
			} else if (e.target && typeof e.target.closest === 'function' &&
				!e.target.closest('#wa-doc-modal-overlay') &&
				!e.target.closest('[data-testid="media-viewer"]') &&
				e.target.closest('[data-testid*="msg-container"], [role="row"], div[data-id], .message-in, .message-out, [data-testid="cell-frame-container"]')) {
				lastClickedDocName = '';
				lastDocumentIntentAt = 0;
			}
		}, true);

		window.closeDocumentViewerAfterNativePreview = function() {
			// The native PDF window is already closed at this point. Only dismiss
			// WhatsApp's own media viewer if it is still present; never send a
			// global Escape because WhatsApp may interpret it as closing the chat.
			var viewer = document.querySelector('[data-testid="media-viewer"]');
			var selectors = [
				'button[data-testid="x-viewer"]', '[data-testid="x-viewer"]',
				'[data-icon="x-viewer"]', '[data-icon="x"]', '[data-icon="back"]',
				'button[aria-label*="Close" i]', 'button[aria-label*="Tutup" i]',
				'[role="button"][aria-label*="Close" i]', '[role="button"][aria-label*="Tutup" i]',
				'button[title*="Close" i]', 'button[title*="Tutup" i]'
			].join(',');
			var candidates = viewer ? viewer.querySelectorAll(selectors) : [];
			var best = null;
			var bestScore = -1;
			for (var i = 0; i < candidates.length; i++) {
				var raw = candidates[i];
				if (raw.closest && raw.closest('#wa-doc-modal-overlay')) continue;
				var control = (raw.closest && raw.closest('button, [role="button"]')) || raw;
				var rect = control.getBoundingClientRect();
				if (rect.width < 8 || rect.height < 8 || rect.bottom <= 0 || rect.right <= 0 ||
					rect.top >= window.innerHeight || rect.left >= window.innerWidth) continue;
				var style = window.getComputedStyle(control);
				if (style.display === 'none' || style.visibility === 'hidden' || Number(style.opacity) === 0) continue;
				var score = 0;
				if (rect.top < window.innerHeight * 0.3) score += 4;
				if (rect.left > window.innerWidth * 0.7) score += 4;
				if (control.closest && control.closest('[role="dialog"], [data-testid*="viewer"], header, [role="toolbar"]')) score += 5;
				if (score > bestScore) { best = control; bestScore = score; }
			}

			if (best && bestScore >= 8) {
				best.click();
			}
			lastDocumentIntentAt = 0;
			lastClickedDocName = '';
		};

		// Handle explicit user clicks on WhatsApp Web's Media Viewer ✕ close button
		// Guarantees immediate exit to chat view even if internal viewer state is desynced
		document.addEventListener('click', function(e) {
			var target = e.target;
			if (!target || typeof target.closest !== 'function') return;
			var viewer = target.closest('[data-testid="media-viewer"]');
			if (!viewer) return;

			var isCloseBtn = target.closest([
				'button[data-testid="x-viewer"]',
				'[data-testid="x-viewer"]',
				'[data-icon="x-viewer"]',
				'[data-icon="x"]',
				'[data-icon="back"]',
				'button[aria-label*="Close" i]',
				'button[aria-label*="Tutup" i]',
				'button[title*="Close" i]',
				'button[title*="Tutup" i]',
				'[data-testid="btn-close"]'
			].join(','));

			if (isCloseBtn) {
				lastDocumentIntentAt = 0;
				lastClickedDocName = '';
				setTimeout(function() {
					var activeViewer = document.querySelector('[data-testid="media-viewer"]');
					if (activeViewer) {
						var escEvt = new KeyboardEvent('keydown', {
							key: 'Escape',
							code: 'Escape',
							keyCode: 27,
							which: 27,
							bubbles: true,
							cancelable: true
						});
						document.dispatchEvent(escEvt);
						window.dispatchEvent(escEvt);
					}
				}, 60);
			}
		}, false);

		// Intercept external link clicks to open in default browser
		document.addEventListener('click', function(e) {
			var target = e.target;
			while (target && target !== document.body && target.tagName !== 'A') {
				target = target.parentElement;
			}
			if (target && target.tagName === 'A' && target.href) {
				try {
					var url = new URL(target.href);
					if (!url.hostname.endsWith('whatsapp.com') && !url.hostname.endsWith('whatsapp.net') && (url.protocol === 'http:' || url.protocol === 'https:')) {
						e.preventDefault();
						e.stopPropagation();
						if (window.openExternalLink) {
							window.openExternalLink(target.href);
						}
					}
				} catch(err) {}
			}
		}, true);

		// Drag & Drop file upload to chat (stabilized for macOS and Windows)
		var lastUploadAt = 0;
		var lastExplicitDownloadAt = 0;
		function isRecentUpload() {
			return (Date.now() - lastUploadAt) < 6000;
		}
		function isRecentExplicitDownload() {
			return (Date.now() - lastExplicitDownloadAt) < 6000;
		}

		waRunModule('drag-drop-paste', function() {
			var dragCounter = 0;
			var dropInProgress = false;

			function getDropZone() {
				return document.querySelector('#main') || document.querySelector('[data-testid="conversation-panel"]') || document.querySelector('[data-testid="chat-list"]') || document.body;
			}

			function isFileDrag(e) {
				var dt = e.dataTransfer;
				if (!dt) return false;
				if (dt.types) {
					for (var i = 0; i < dt.types.length; i++) {
						if (dt.types[i] === 'Files') return true;
					}
				}
				return false;
			}

			function isChatDrop(e) {
				var target = e.target;
				if (target && target.closest && target.closest('#wa-settings-modal, #wa-doc-modal-overlay, #wa-onboarding-overlay, [role="dialog"]')) {
					if (e.stopImmediatePropagation) e.stopImmediatePropagation();
					return false;
				}
				return true;
			}

			function handleDragEnter(e) {
				if (!isFileDrag(e) || !isChatDrop(e)) return;
				dragCounter++;
				if (dragCounter === 1) {
					var kinds = '';
					try { kinds = (e.dataTransfer && e.dataTransfer.types) ? Array.prototype.join.call(e.dataTransfer.types, ',') : ''; } catch (err) {}
					waDiag('drag', 'file drag entered (types=' + kinds + ')');
				}
				e.preventDefault();
				// Do NOT stopPropagation — let WhatsApp's own dragenter handlers also fire
				// so its native drop zone activates (needed for document drops)
				var dz = getDropZone();
				if (dz) dz.classList.add('wa-drag-over');
			}

			function handleDragLeave(e) {
				dragCounter--;
				if (dragCounter <= 0) {
					dragCounter = 0;
					var dz = getDropZone();
					if (dz) dz.classList.remove('wa-drag-over');
				}
			}

			function handleDragOver(e) {
				if (!isFileDrag(e) || !isChatDrop(e)) return;
				e.preventDefault();
				// Do NOT stopPropagation — WhatsApp needs dragover to reach #main
				// for its native drop handler to accept the drop event
				e.dataTransfer.dropEffect = 'copy';
			}

			function isMediaFile(file) {
				if (!file) return false;
				var t = (file.type || '').toLowerCase();
				var n = (file.name || '').toLowerCase();
				if (t.startsWith('image/') || t.startsWith('video/')) return true;
				return /\.(jpe?g|png|gif|webp|bmp|svg|ico|heic|heif|mp4|mov|m4v|3gp|mkv|avi|webm)$/i.test(n);
			}

			function areAllMediaFiles(files) {
				if (!files || !files.length) return false;
				for (var i = 0; i < files.length; i++) {
					if (!isMediaFile(files[i])) return false;
				}
				return true;
			}

			function findAttachButton() {
				return document.querySelector(
					'[data-testid="attach-menu-plus"], ' +
					'[data-testid="conversation-clip"], ' +
					'[data-testid="clip"], [data-icon="clip"], ' +
					'[data-testid="plus"], [data-icon="plus"], ' +
					'#main footer [role="button"][aria-label*="Attach" i], ' +
					'#main footer [role="button"][aria-label*="Lampirkan" i], ' +
					'#main footer button[aria-label*="Attach" i], ' +
					'#main footer button[aria-label*="Lampirkan" i], ' +
					'button[aria-label*="Attach" i], button[aria-label*="Lampirkan" i], ' +
					'[role="button"][aria-label*="Attach" i], [role="button"][aria-label*="Lampirkan" i], ' +
					'button[title*="Attach" i], button[title*="Lampirkan" i]'
				);
			}

			function findInputInOrNear(el) {
				if (!el) return null;
				var inp = el.querySelector('input[type="file"]');
				if (inp) return inp;
				var container = el.closest('li, [role="menuitem"], [role="button"], [data-testid*="attach"]');
				if (container) {
					inp = container.querySelector('input[type="file"]');
					if (inp) return inp;
				}
				if (el.parentElement) {
					inp = el.parentElement.querySelector('input[type="file"]');
					if (inp) return inp;
				}
				return null;
			}

			function findMediaInput() {
				var selectors = [
					'li[data-testid*="attach-media"]',
					'li[data-testid*="attach-image"]',
					'li[data-testid*="image"]',
					'[data-testid*="attach-media"]',
					'[data-testid*="attach-image"]',
					'[data-testid="mi-attach-media"]',
					'[data-testid="attach-image"]',
					'[data-icon="attach-image"]',
					'[data-icon="image"]',
					'[aria-label*="Photos & videos" i]',
					'[aria-label*="Foto & video" i]',
					'[aria-label*="Fotos y videos" i]',
					'[aria-label*="Fotos e vídeos" i]',
					'[title*="Photos & videos" i]',
					'[title*="Foto & video" i]'
				];
				for (var s = 0; s < selectors.length; s++) {
					var el = document.querySelector(selectors[s]);
					if (el) {
						var inp = findInputInOrNear(el);
						if (inp) return inp;
					}
				}

				var allInputs = document.querySelectorAll('input[type="file"]');
				for (var i = 0; i < allInputs.length; i++) {
					var input = allInputs[i];
					if (input.closest && input.closest('[data-testid*="sticker"], [aria-label*="sticker" i], [aria-label*="stiker" i]')) {
						continue;
					}
					var accept = (input.getAttribute('accept') || '').toLowerCase();
					if (accept.indexOf('image/png,image/jpeg,image/webp') !== -1 && accept.indexOf('image/*') === -1) {
						continue;
					}
					if (accept.indexOf('image/*') !== -1 || accept.indexOf('video') !== -1) {
						return input;
					}
				}
				return null;
			}

			// Find a hidden document file input that is pre-rendered in the DOM by WhatsApp Web.
			// WhatsApp pre-renders hidden file inputs even before the attach menu is opened.
			// The document input typically has accept="*" or no accept attribute.
			function findDocumentInput() {
				var allInputs = document.querySelectorAll('input[type="file"]');
				for (var i = 0; i < allInputs.length; i++) {
					var input = allInputs[i];

					// Skip sticker inputs
					if (input.closest && input.closest('[data-testid*="sticker"], [aria-label*="sticker" i], [aria-label*="stiker" i]')) {
						continue;
					}

					var accept = (input.getAttribute('accept') || '').toLowerCase().trim();

					// Skip clearly media-only inputs (image/* or video/* without broad acceptance)
					if (accept === 'image/*' || accept === 'video/*') continue;
					if (accept.indexOf('image/*') !== -1 && accept.indexOf('video') !== -1 &&
					    accept.indexOf('pdf') === -1 && accept.indexOf('application') === -1 && accept !== '*') {
						continue;
					}
					if (accept.indexOf('image/png,image/jpeg,image/webp') !== -1 && accept.indexOf('*') === -1) {
						continue;
					}

					// Document inputs:
					//  - accept="*" or accept="*/*" (accept all)
					//  - accept="" or no accept attribute (no restriction)
					//  - accept contains document/application types
					if (accept === '*' || accept === '*/*' || accept === '' ||
					    accept.indexOf('document') !== -1 || accept.indexOf('application') !== -1 ||
					    accept.indexOf('pdf') !== -1) {
						return input;
					}
				}
				return null;
			}

			function setFilesOnInput(fileInput, files) {
				if (!fileInput || !files || files.length === 0) return false;
				try {
					var dt = new DataTransfer();
					for (var i = 0; i < files.length; i++) dt.items.add(files[i]);
					var setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'files');
					if (setter && setter.set) {
						setter.set.call(fileInput, dt.files);
					} else {
						fileInput.files = dt.files;
					}
					if (!fileInput.files || fileInput.files.length !== files.length) {
						fileInput.files = dt.files;
					}
					fileInput.dispatchEvent(new Event('input', { bubbles: true, composed: true }));
					fileInput.dispatchEvent(new Event('change', { bubbles: true, composed: true }));
					return true;
				} catch (err) {
					return false;
				}
			}

			// WhatsApp mounts its file inputs lazily: until the attach menu has
			// been opened there is often no input[type=file] in the DOM at all,
			// so the injection below found nothing and a dropped file did
			// nothing visible. Clicking the attach button forces WhatsApp to
			// render the menu (and with it the inputs) so the retry loop can
			// fill them. The menu item itself is only clicked for media, where
			// it merely mounts the in-app editor; the document entry opens the
			// OS file picker, which must never appear behind the user's back.
			function openAttachMenuForInjection(isMedia) {
				var btn = findAttachButton();
				if (!btn) return false;
				var opened = false;
				try {
					btn.click();
					opened = true;
				} catch (e) {}
				if (!opened) return false;
				if (isMedia) {
					var itemSelectors = [
						'li[data-testid*="attach-media"]',
						'[data-testid*="attach-media"]',
						'[data-icon="attach-image"]',
						'[aria-label*="Photos & videos" i]',
						'[aria-label*="Foto & video" i]'
					];
					for (var i = 0; i < itemSelectors.length; i++) {
						var el = document.querySelector(itemSelectors[i]);
						if (el) {
							var clickable = (el.closest && el.closest('li, [role="button"], button')) || el;
							try { clickable.click(); } catch (e) {}
							break;
						}
					}
				}
				return true;
			}

			// Only used for media injection (documents are handled natively by WhatsApp).
			function injectFiles(files, attempt, isMedia) {
				if (isMedia === undefined) isMedia = areAllMediaFiles(files);

				var targetInput = isMedia ? findMediaInput() : findDocumentInput();
				if (targetInput && setFilesOnInput(targetInput, files)) {
					waDiag('drop', 'injected ' + files.length + ' file(s) as ' + (isMedia ? 'media' : 'document') + ' (attempt ' + attempt + ')');
					dropInProgress = false;
					return true;
				}

				// Give WhatsApp a nudge to mount its inputs, then keep probing.
				if (attempt === 6 || attempt === 18) {
					var opened = openAttachMenuForInjection(isMedia);
					waDiag('drop', 'no ' + (isMedia ? 'media' : 'document') + ' input at attempt ' + attempt + '; attach menu ' + (opened ? 'opened' : 'not found'));
				}

				if (attempt < 40) {
					setTimeout(function() { injectFiles(files, attempt + 1, isMedia); }, 40);
				} else {
					waDiag('drop', 'gave up: no file input appeared after 40 attempts');
					dropInProgress = false;
				}
				return false;
			}

			function clearDragVisualState() {
				dragCounter = 0;
				var dz = getDropZone();
				if (dz) dz.classList.remove('wa-drag-over');
			}

			function handleDrop(e) {
				// Reset the drag visual state on EVERY drop, before any early
				// return. The wa-drag-over class sets pointer-events:none on
				// every element, so a drop that lands on an excluded target
				// (a dialog, the settings modal) or arrives with an empty
				// file list (cloud placeholder files, e.g. OneDrive on
				// Windows) used to leave the class stuck until reload — every
				// click in the app went dead, including selecting a contact
				// from the @mention popup, while typing and Enter kept
				// working.
				clearDragVisualState();
				if (!isFileDrag(e)) { waDiag('drop', 'ignored: no Files in dataTransfer'); return; }
				if (!isChatDrop(e)) { waDiag('drop', 'ignored: excluded target'); return; }
				if (dropInProgress) { waDiag('drop', 'ignored: another drop is in progress'); return; }

				var files = Array.prototype.slice.call((e.dataTransfer && e.dataTransfer.files) || []);
				if (!files || files.length === 0) { waDiag('drop', 'ignored: empty file list'); return; }

				var isMedia = areAllMediaFiles(files);
				var described = files.slice(0, 3).map(function(f) {
					return (f.name || '?') + ' [' + (f.type || '?') + ', ' + (f.size || 0) + 'B]';
				}).join('; ');
				waDiag('drop', 'received ' + files.length + ' file(s) media=' + isMedia + ': ' + described);

				// Prevent browser navigation (navigating to file:// URL)
				e.preventDefault();
				lastUploadAt = Date.now(); // prevent download interceptor from triggering
				// A second drop arriving while this one is still being staged
				// would inject over the first batch.
				dropInProgress = true;

				// Do NOT stopImmediatePropagation so WhatsApp's native drop handler
				// on #main / conversation-panel receives the drop event for BOTH
				// media (photos/videos) and documents (PDF, Office, etc.).
				//
				// The probe that decides whether that native handler worked used
				// to accept any [role="dialog"] as proof. WhatsApp keeps dialog
				// containers mounted permanently, so the probe always concluded
				// "WhatsApp handled it", the injection fallback never ran, and a
				// dropped file silently did nothing. Only a real staging surface
				// counts now, and for documents it must also mention the dropped
				// file name, so an unrelated open dialog cannot masquerade as one.
				var droppedNames = files.map(function(f) { return String(f.name || '').toLowerCase(); }).filter(Boolean);
				function waDropStaged() {
					var editor = document.querySelector(
						'[data-testid="media-editor"], [data-testid="image-editor"], ' +
						'[data-testid="drawer-middle"], [data-testid="document-preview"], ' +
						'[data-animate-modal-popup="true"]'
					);
					if (!editor) return false;
					// The media editor exists only once media has been staged.
					if (isMedia) return true;
					var text = String(editor.textContent || '').toLowerCase();
					for (var i = 0; i < droppedNames.length; i++) {
						if (droppedNames[i] && text.indexOf(droppedNames[i]) !== -1) return true;
					}
					return false;
				}

				var waNativeEditorChecks = 0;
				var waNativeEditorPoll = setInterval(function() {
					waNativeEditorChecks++;
					var staged = waDropStaged();
					if (staged || waNativeEditorChecks >= 4) {
						clearInterval(waNativeEditorPoll);
						waDiag('drop', 'native staging after ' + waNativeEditorChecks + ' probe(s): ' + staged);
						if (staged) {
							dropInProgress = false;
						} else {
							// Cleared by injectFiles when the retry loop settles.
							injectFiles(files, 0, isMedia);
							setTimeout(function() { dropInProgress = false; }, 4000);
						}
					}
				}, 350);
			}

			// File-picker uploads do not pass through the drag/drop handler above.
			// Mark them as uploads as soon as WhatsApp receives the selected files so
			// the document preview hooks below do not mistake the composer blob for a
			// downloaded attachment.
			function handleFileInputChange(e) {
				var input = e && e.target;
				if (!input || input.tagName !== 'INPUT' || input.type !== 'file') return;
				if (input.files && input.files.length > 0) lastUploadAt = Date.now();
			}

			document.addEventListener('dragenter', handleDragEnter, true);
			document.addEventListener('dragleave', handleDragLeave, true);
			document.addEventListener('dragover', handleDragOver, true);
			document.addEventListener('drop', handleDrop, true);
			// Safety nets: a drag that never produces a matching dragleave
			// (cancelled via Esc, source outside the page, or the window
			// losing focus mid-drag) must not leave the class behind.
			document.addEventListener('dragend', clearDragVisualState, true);
			window.addEventListener('blur', clearDragVisualState);
			document.addEventListener('change', handleFileInputChange, true);
		});

		// Helper: Decode base64 dataURI to Uint8Array
		function base64ToUint8Array(dataUri) {
			try {
				var base64 = dataUri.indexOf(';base64,') !== -1 ? dataUri.split(';base64,')[1] : dataUri;
				var binary = atob(base64);
				var bytes = new Uint8Array(binary.length);
				for (var i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
				return bytes;
			} catch (e) {
				return null;
			}
		}

		async function decompressDeflateRaw(compressedData) {
			if (typeof DecompressionStream === 'undefined') return null;
			try {
				var ds = new DecompressionStream('deflate-raw');
				var stream = new Response(compressedData).body.pipeThrough(ds);
				return await new Response(stream).text();
			} catch (e) {
				try {
					var ds2 = new DecompressionStream('deflate');
					var stream2 = new Response(compressedData).body.pipeThrough(ds2);
					return await new Response(stream2).text();
				} catch (e2) {
					return null;
				}
			}
		}

		// Helper: Read a specific file from ZIP payload (e.g. word/document.xml, xl/worksheets/sheet1.xml)
		async function readZipEntryText(uint8Array, targetPath) {
			if (!uint8Array || uint8Array.length < 30) return null;
			try {
				var view = new DataView(uint8Array.buffer, uint8Array.byteOffset, uint8Array.byteLength);
				var offset = 0;
				while (offset < uint8Array.length - 30) {
					if (view.getUint32(offset, true) === 0x04034b50) {
						var compMethod = view.getUint16(offset + 8, true);
						var compSize = view.getUint32(offset + 18, true);
						var nameLen = view.getUint16(offset + 26, true);
						var extraLen = view.getUint16(offset + 28, true);
						var nameBytes = uint8Array.subarray(offset + 30, offset + 30 + nameLen);
						var name = new TextDecoder().decode(nameBytes);
						var dataStart = offset + 30 + nameLen + extraLen;
						var dataEnd = dataStart + compSize;

						if (name.toLowerCase() === targetPath.toLowerCase()) {
							var compressedData = uint8Array.subarray(dataStart, dataEnd);
							if (compMethod === 0) {
								return new TextDecoder().decode(compressedData);
							} else if (compMethod === 8) {
								return await decompressDeflateRaw(compressedData);
							}
						}
						offset = dataEnd > offset ? dataEnd : (offset + 1);
					} else {
						offset++;
					}
				}
			} catch (e) {
				console.warn('Zip read error:', e);
			}
			return null;
		}

		function parsePptxToHtml(slideXmls) {
			if (!slideXmls || !slideXmls.length) return '';
			var html = ['<div style="width:100%;height:100%;overflow-y:auto;padding:24px 16px;box-sizing:border-box;display:flex;flex-direction:column;align-items:center;background:#0c1317;">'];
			for (var i = 0; i < slideXmls.length; i++) {
				var xml = slideXmls[i];
				if (!xml) continue;
				var tMatches = xml.match(/<a:t\b[^>]*>([\s\S]*?)<\/a:t>/g) || [];
				var lines = [];
				for (var t = 0; t < tMatches.length; t++) {
					var rawT = tMatches[t].replace(/<a:t\b[^>]*>|<\/a:t>/g, '');
					rawT = rawT.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').trim();
					if (rawT) lines.push(rawT);
				}
				if (lines.length) {
					html.push('<div style="width:100%;max-width:760px;background:#ffffff;border-radius:8px;box-shadow:0 4px 16px rgba(0,0,0,0.4);padding:28px 32px;box-sizing:border-box;margin-bottom:18px;">');
					html.push('<div style="font-size:11px;font-weight:700;color:#00a884;text-transform:uppercase;margin-bottom:10px;letter-spacing:0.5px;">Slide ' + (i + 1) + '</div>');
					html.push('<h3 style="font-size:17px;font-weight:700;margin:0 0 10px;color:#111b21;">' + lines[0] + '</h3>');
					for (var l = 1; l < lines.length; l++) {
						html.push('<p style="font-size:13px;color:#3b4a54;margin:5px 0;line-height:1.5;">• ' + lines[l] + '</p>');
					}
					html.push('</div>');
				}
			}
			html.push('</div>');
			return html.length > 2 ? html.join('') : '';
		}

		function parseDocxToHtml(xmlStr) {
			if (!xmlStr) return '';
			var pMatches = xmlStr.match(/<w:p\b[\s\S]*?<\/w:p>/g) || [];
			var html = [];
			for (var i = 0; i < pMatches.length; i++) {
				var pStr = pMatches[i];
				var isH1 = /<w:pStyle\b[^>]*w:val="Heading1"/i.test(pStr);
				var isH2 = /<w:pStyle\b[^>]*w:val="Heading2"/i.test(pStr);
				var isH3 = /<w:pStyle\b[^>]*w:val="Heading[3-6]"/i.test(pStr);
				var rMatches = pStr.match(/<w:r\b[\s\S]*?<\/w:r>/g) || [];
				var pText = '';
				for (var j = 0; j < rMatches.length; j++) {
					var rStr = rMatches[j];
					var isBold = /<w:b\b/.test(rStr);
					var isItalic = /<w:i\b/.test(rStr);
					var tMatches = rStr.match(/<w:t\b[^>]*>([\s\S]*?)<\/w:t>/g) || [];
					for (var k = 0; k < tMatches.length; k++) {
						var tVal = tMatches[k].replace(/<w:t\b[^>]*>|<\/w:t>/g, '');
						tVal = tVal.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
						if (isBold) tVal = '<strong>' + tVal + '</strong>';
						if (isItalic) tVal = '<em>' + tVal + '</em>';
						pText += tVal;
					}
				}
				if (pText.trim()) {
					if (isH1) html.push('<h2 style="color:#111b21;margin:18px 0 8px;font-size:18px;font-weight:700;">' + pText + '</h2>');
					else if (isH2) html.push('<h3 style="color:#111b21;margin:14px 0 6px;font-size:16px;font-weight:600;">' + pText + '</h3>');
					else if (isH3) html.push('<h4 style="color:#111b21;margin:12px 0 4px;font-size:14px;font-weight:600;">' + pText + '</h4>');
					else html.push('<p style="color:#222e35;margin:8px 0;line-height:1.65;font-size:13.5px;">' + pText + '</p>');
				}
			}
			return html.join('');
		}

		// Spreadsheet preview (.xlsx, .xls, .csv) is rendered via the bundled SheetJS
		// library (see renderSpreadsheetPreview / showInAppDocModal below), which can
		// read both modern OOXML and legacy binary Excel formats directly from bytes,
		// so a hand-rolled XML/CSV parser is no longer needed here.

		async function previewAttachment(name, blob, ownedUrl) {
			if (window.dismissStuckViewer) window.dismissStuckViewer();
			if (window.quickLookNative && window.saveBlobToDiskChunked && blob.size <= 128*1024*1024 &&
				/\.(docx?|xlsx?|pptx?|rtf|txt|csv|pdf)$/i.test(name)) {
				try {
					if (await window.saveBlobToDiskChunked(blob, name, true)) {
						if (ownedUrl) URL.revokeObjectURL(ownedUrl);
						return;
					}
				} catch (err) { waDiag('doc', 'Quick Look unavailable'); }
			}
			if (ownedUrl || blob.size > 12*1024*1024) {
				showInAppDocModal(name, ownedUrl, '', '', ownedUrl, blob);
				return;
			}
			var reader = new FileReader();
			reader.onloadend = function() {
				showInAppDocModal(name, '', '', reader.result || '', '', blob);
			};
			reader.readAsDataURL(blob);
		}

		// In-App Document Preview Modal Overlay (PDF, Excel, Word, Text)
		function showInAppDocModal(filename, blobUrl, savedPath, dataUri, ownedBlobUrl, rawBlob) {
			var existing = document.getElementById('wa-doc-modal-overlay');
			if (existing && existing.disposePreview) existing.disposePreview();

			// Immediately dismiss WhatsApp Web's stuck background viewer
			if (window.dismissStuckViewer) window.dismissStuckViewer();

			var ext = (filename && filename.indexOf('.') !== -1 ? filename.split('.').pop() : '').toLowerCase();
			var isPdf = ext === 'pdf';
			var isExcel = ext === 'xlsx' || ext === 'xls' || ext === 'csv';
			var isWord = ext === 'docx' || ext === 'doc' || ext === 'rtf' || ext === 'txt';
			var isPpt = ext === 'pptx' || ext === 'ppt';

			// WKWebView has no reliable built-in renderer for PDF blob URLs.
			// On macOS, render the already-saved file with PDFKit instead.
			if (isPdf && savedPath && window.showPDFPreviewNative) {
				if (window.dismissStuckViewer) window.dismissStuckViewer();
				var opened = false;
				try {
					opened = !!window.showPDFPreviewNative(savedPath);
				} catch (e) {
					waDiag('doc', 'native PDF preview threw: ' + (e && e.message ? e.message : e));
				}
				waDiag('doc', 'native PDF preview for ' + filename + ' -> ' + opened);
				if (opened) {
					if (ownedBlobUrl) {
						try { URL.revokeObjectURL(ownedBlobUrl); } catch (e) {}
					}
					return;
				}
				// PDFKit could not take the file (missing, unreadable, or a
				// rejected path): fall through to the card below so the user
				// still has an explicit way to open or save it. The blob URL is
				// intentionally not revoked here - the card still needs it.
				showFloatingToast('⚠️ Could not render this PDF in-app — open it instead');
			}

			var docIcon = '📄';
			var openBtnText = '📂 Open in System App';
			var docTypeLabel = 'Document';
			if (isPdf) {
				docIcon = '📄';
				openBtnText = '📂 Open in System App';
				docTypeLabel = 'PDF Document';
			} else if (isExcel) {
				docIcon = '📊';
				openBtnText = '📊 Open in Excel / Numbers';
				docTypeLabel = 'Excel Spreadsheet';
			} else if (isWord) {
				docIcon = '📝';
				openBtnText = '📝 Open in Word / Pages';
				docTypeLabel = 'Word Document';
			} else if (isPpt) {
				docIcon = '📽️';
				openBtnText = '📽️ Open in PowerPoint / Keynote';
				docTypeLabel = 'PowerPoint Presentation';
			}

			// The dim below is deliberately flat, with no backdrop blur. Blurring
			// a full-viewport fixed element forces an offscreen compositing pass
			// on every frame, so scrolling the preview inside the modal
			// re-blurred the whole page each frame -- that was the preview
			// feeling heavier than the built-in one. The account-switch veil in
			// this same file avoids that effect for exactly this reason, and the
			// onboarding panel is kept free of it too. A denser dim carries the
			// same visual weight at a fraction of the cost. This comment names
			// the effect in prose on purpose: the literal CSS token must not
			// appear in this function, so the regression guard stays meaningful.
			var overlay = document.createElement('div');
			overlay.id = 'wa-doc-modal-overlay';
			overlay.style.cssText = 'position:fixed;top:0;left:0;width:100%;height:100%;background:rgba(0,0,0,0.92);z-index:99999999;display:flex;flex-direction:column;align-items:center;justify-content:center;padding:16px;box-sizing:border-box;animation:waFadeIn 0.2s ease;';

			var modal = document.createElement('div');
			modal.style.cssText = 'width:94%;max-width:1020px;height:92%;background:#111b21;border:1px solid rgba(255,255,255,0.14);border-radius:12px;display:flex;flex-direction:column;overflow:hidden;box-shadow:0 8px 24px rgba(0,0,0,0.55);transform:translateZ(0);';

			// Header
			var header = document.createElement('div');
			header.style.cssText = 'display:flex;align-items:center;justify-content:space-between;padding:10px 16px;border-bottom:1px solid rgba(255,255,255,0.08);background:#202c33;flex-shrink:0;';
			header.innerHTML = '' +
				'<div style="display:flex;align-items:center;gap:10px;min-width:0;">' +
				'  <span style="font-size:22px;">' + docIcon + '</span>' +
				'  <div style="min-width:0;">' +
				'    <strong style="font-size:13.5px;color:#e9edef;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;display:block;max-width:420px;" title="' + escapeHtml(filename) + '">' + escapeHtml(filename) + '</strong>' +
				'    <span style="font-size:11px;color:#8696a0;">' + docTypeLabel + ' · Direct Preview</span>' +
				'  </div>' +
				'</div>' +
				'<div style="display:flex;align-items:center;gap:8px;">' +
				'  <button id="wa-btn-open-preview" style="background:#00a884;color:#111b21;border:none;padding:6px 14px;border-radius:6px;font-size:12px;font-weight:600;cursor:pointer;display:flex;align-items:center;gap:4px;box-shadow:0 2px 6px rgba(0,168,132,0.3);">' +
				'    ' + openBtnText +
				'  </button>' +
				'  <button id="wa-btn-folder-doc" style="background:#2a3942;color:#e9edef;border:1px solid rgba(255,255,255,0.1);padding:6px 12px;border-radius:6px;font-size:12px;font-weight:500;cursor:pointer;' + (savedPath ? '' : 'display:none;') + '">' +
				'    📂 Show in Folder' +
				'  </button>' +
				'  <button id="wa-btn-save-doc" style="background:#2a3942;color:#e9edef;border:1px solid rgba(255,255,255,0.1);padding:6px 12px;border-radius:6px;font-size:12px;font-weight:500;cursor:pointer;">' +
				'    💾 Download' +
				'  </button>' +
				'  <button id="wa-btn-close-doc" style="background:transparent;border:none;color:#8696a0;cursor:pointer;font-size:20px;padding:4px 8px;border-radius:6px;line-height:1;">✕</button>' +
				'</div>';
			modal.appendChild(header);

			// Body Container
			var body = document.createElement('div');
			body.style.cssText = 'flex:1;width:100%;height:100%;position:relative;background:#0c1317;overflow:hidden;display:flex;flex-direction:column;align-items:center;justify-content:center;';
			modal.appendChild(body);

			function triggerOpenSystem() {
				if (savedPath && window.showPDFPreviewNative && isPdf) {
					window.showPDFPreviewNative(savedPath);
				} else if (savedPath && window.openFileNative) {
					Promise.resolve(window.openFileNative(savedPath)).then(function(opened) {
						// The native side refuses to RUN programs received in a chat and
						// reveals them in their folder instead (#87); say why nothing ran.
						if (opened === false && /\.(exe|com|bat|cmd|msi|msp|scr|pif|cpl|hta|js|jse|vbs|vbe|wsf|wsh|ps1|psm1|lnk|url|reg|appref-ms|msc|jar|chm|sct|wsc|ws|vb|msix|msixbundle|appx|appxbundle|appinstaller|application|gadget|diagcab|settingcontent-ms|library-ms|search-ms|scf|iqy|xll|ps1xml|psd1|jnlp|action|prefpane|app|command|tool|pkg|mpkg|workflow|scpt|scptd|applescript|terminal|webloc|inetloc|fileloc|sh|bash|zsh|csh|ksh|fish|py|pl|rb|desktop|run|appimage)[.\s]*$/i.test(String(savedPath)) && window.showFloatingToast) {
							window.showFloatingToast('This file is a program, so it was shown in its folder instead of being run.');
						}
					}).catch(function() {});
				} else if (window.previewDocumentNative) {
					window.previewDocumentNative(filename, dataUri || blobUrl);
				}
			}

			function renderCardFallback(hint) {
				var displayPath = savedPath || 'Not saved to disk yet';
				var statusBadge = savedPath ? (docTypeLabel + ' · Saved') : (docTypeLabel + ' · Preview');
				var defaultHint = savedPath
					? ('The ' + docTypeLabel + ' is saved on your computer. Click below to open it in your default application.')
					: ('In-app preview is not available for this ' + docTypeLabel + '. Click Download to save it, or Open to view.');
				body.innerHTML = '' +
					'<div style="display:flex;flex-direction:column;align-items:center;justify-content:center;padding:40px;text-align:center;">' +
					'  <div style="font-size:64px;margin-bottom:16px;">' + docIcon + '</div>' +
					'  <h2 style="color:#e9edef;font-size:18px;font-weight:600;margin:0 0 8px;max-width:540px;word-break:break-all;">' + escapeHtml(filename) + '</h2>' +
					'  <div style="color:#00a884;font-size:12px;font-weight:600;text-transform:uppercase;letter-spacing:0.5px;margin-bottom:12px;">' + statusBadge + '</div>' +
					'  <p style="color:#8696a0;font-size:13px;max-width:460px;line-height:1.5;margin:0 0 16px;">' +
					(hint || defaultHint) +
					'  </p>' +
					'  <div style="font-family:monospace;font-size:11px;color:#8696a0;background:rgba(255,255,255,0.06);padding:6px 14px;border-radius:6px;max-width:520px;overflow:hidden;text-overflow:ellipsis;margin-bottom:24px;border:1px solid rgba(255,255,255,0.08);">' + escapeHtml(displayPath) + '</div>' +
					'  <div style="display:flex;gap:12px;align-items:center;">' +
					'    <button id="wa-btn-card-launch" style="background:#00a884;color:#111b21;border:none;padding:10px 24px;border-radius:8px;font-size:13.5px;font-weight:600;cursor:pointer;display:flex;align-items:center;gap:6px;box-shadow:0 4px 12px rgba(0,168,132,0.3);">' +
					openBtnText +
					'    </button>' +
					(savedPath ? (
					'    <button id="wa-btn-card-folder" style="background:#2a3942;color:#e9edef;border:1px solid rgba(255,255,255,0.1);padding:10px 20px;border-radius:8px;font-size:13px;font-weight:500;cursor:pointer;">' +
					'📂 Show in Folder' +
					'    </button>'
					) : '') +
					'  </div>' +
					'</div>';
				var cardBtn = document.getElementById('wa-btn-card-launch');
				if (cardBtn) cardBtn.onclick = triggerOpenSystem;
				var folderBtn = document.getElementById('wa-btn-card-folder');
				if (folderBtn) folderBtn.onclick = function() {
					if (window.openDownloadDirNative) window.openDownloadDirNative();
				};
			}

			// Lazy-load SheetJS (xlsx.core.min.js) only when spreadsheet preview is first needed.
			var xlsxLoadPromise = null;
			function ensureXLSXLoaded() {
				// Only a library that exposes XLSX.utils is usable; an empty stub would
				// make every later XLSX.utils call throw, so treat that as "not loaded".
				if (window.XLSX && window.XLSX.utils) return Promise.resolve();
				if (xlsxLoadPromise) return xlsxLoadPromise;
				xlsxLoadPromise = new Promise(function(resolve, reject) {
					// Fetch the bundled SheetJS from the native side
					if (window.loadXLSXLibraryNative) {
						window.loadXLSXLibraryNative().then(function(jsCode) {
							try {
								  eval(jsCode);
								  // If the host page happens to expose CommonJS exports/module,
								  // the SheetJS core build initialises that object instead of a global
								  // and leaves window.XLSX as an empty stub. The direct eval above also
								  // created an eval-scoped XLSX binding, so prefer it in that case.
								  if (typeof XLSX !== 'undefined' && (!window.XLSX || !window.XLSX.utils)) {
								      window.XLSX = XLSX;
								  }
								  if (!window.XLSX || !window.XLSX.utils) {
								      throw new Error('spreadsheet library failed to initialise');
								  }
								  resolve();
							} catch (e) {
								  reject(e);
							}
						}).catch(reject);
					} else {
						reject(new Error('loadXLSXLibraryNative not available'));
					}
				});
				return xlsxLoadPromise;
			}

			// Spreadsheets arrive from any contact, and SheetJS has had parser
			// CVEs (prototype pollution, ReDoS - #86). Parsing therefore runs in
			// a dedicated Web Worker: a crafted file can neither pollute this
			// page's prototypes nor reach window.*Native bridges, and a parser
			// stuck in a pathological regex is terminated instead of freezing
			// WhatsApp. The worker keeps the workbook and returns one sheet's
			// HTML at a time, which still goes through sanitizeSheetHtml here.
			// Only when the page refuses to create a worker at all (CSP, old
			// engine) does the preview fall back to the in-page parser.
			var XLSX_PREVIEW_MAX_ROWS = 5001;
			var XLSX_WORKER_BOOT = '\n;(function(){var wb=null,book=0;' +
				'self.onmessage=function(e){var m=e.data||{};try{' +
				'if(m.op==="open"){wb=XLSX.read(m.b64,{type:"base64",cellDates:true,sheetRows:' + XLSX_PREVIEW_MAX_ROWS + '});book=m.id;' +
				'self.postMessage({id:m.id,book:book,names:(wb.SheetNames||[]).slice(0,100)});}' +
				'else if(m.op==="sheet"){if(!wb||m.book!==book||!wb.Sheets[m.name])throw new Error("sheet unavailable");' +
				'self.postMessage({id:m.id,html:XLSX.utils.sheet_to_html(wb.Sheets[m.name],{id:"wa-xlsx-table"})});}' +
				'}catch(err){self.postMessage({id:m.id,error:String(err&&err.message||err)});}};' +
				'self.postMessage({ready:true});})();';
			// These live per preview modal. closeDocModal disposes of the worker:
			// without that, every spreadsheet opened left a worker alive holding
			// SheetJS and the whole parsed workbook for the rest of the session.
			var xlsxDisposed = false;
			var xlsxWorker = null;
			var xlsxWorkerPromise = null;
			var xlsxRequestSeq = 0;
			var xlsxPending = {};

			function workerUnavailable(message) {
				var err = new Error(message);
				err.workerUnavailable = true;
				return err;
			}

			function resetXlsxWorker(reason) {
				if (xlsxWorker) {
					try { xlsxWorker.terminate(); } catch (e) {}
				}
				xlsxWorker = null;
				xlsxWorkerPromise = null;
				Object.keys(xlsxPending).forEach(function(key) {
					var pending = xlsxPending[key];
					delete xlsxPending[key];
					clearTimeout(pending.timer);
					pending.reject(new Error(reason));
				});
			}

			function getXlsxWorker() {
				if (xlsxWorkerPromise) return xlsxWorkerPromise;
				xlsxWorkerPromise = new Promise(function(resolve, reject) {
					if (typeof Worker !== 'function' || typeof Blob !== 'function' || !window.URL || typeof URL.createObjectURL !== 'function' || !window.loadXLSXLibraryNative) {
						reject(workerUnavailable('worker unavailable'));
						return;
					}
					Promise.resolve(window.loadXLSXLibraryNative()).then(function(jsCode) {
						var url = null;
						var worker = null;
						try {
							url = URL.createObjectURL(new Blob([String(jsCode || ''), XLSX_WORKER_BOOT], { type: 'text/javascript' }));
							worker = new Worker(url);
						} catch (e) {
							if (url) URL.revokeObjectURL(url);
							reject(workerUnavailable('worker blocked: ' + (e && e.message)));
							return;
						}
						var started = false;
						function failStart(why) {
							if (started) return;
							started = true;
							clearTimeout(startTimer);
							URL.revokeObjectURL(url);
							try { worker.terminate(); } catch (e) {}
							reject(workerUnavailable(why));
						}
						var startTimer = setTimeout(function() { failStart('worker did not start'); }, 4000);
						worker.onmessage = function(ev) {
							var msg = ev.data || {};
							if (msg.ready) {
								if (started) return;
								started = true;
								clearTimeout(startTimer);
								URL.revokeObjectURL(url);
								if (xlsxDisposed) {
									// The preview was closed while the worker booted.
									try { worker.terminate(); } catch (e) {}
									reject(new Error('preview closed'));
									return;
								}
								xlsxWorker = worker;
								resolve(worker);
								return;
							}
							var pending = xlsxPending[msg.id];
							if (!pending) return;
							delete xlsxPending[msg.id];
							clearTimeout(pending.timer);
							if (msg.error) pending.reject(new Error(msg.error));
							else pending.resolve(msg);
						};
						worker.onerror = function(ev) {
							if (ev && ev.preventDefault) ev.preventDefault();
							if (!started) failStart('worker failed to start');
							else resetXlsxWorker('spreadsheet worker crashed');
						};
					}).catch(function(e) {
						reject(workerUnavailable('library unavailable: ' + (e && e.message)));
					});
				});
				// A failed start must not be cached forever; the next preview retries.
				xlsxWorkerPromise.catch(function() { xlsxWorkerPromise = null; });
				return xlsxWorkerPromise;
			}

			function xlsxWorkerCall(message) {
				return getXlsxWorker().then(function(worker) {
					return new Promise(function(resolve, reject) {
						var id = ++xlsxRequestSeq;
						message.id = id;
						// A parse that takes this long is pathological (ReDoS-class
						// input): kill the worker - which rejects this request too -
						// rather than let it burn a core behind the preview.
						var timer = setTimeout(function() { resetXlsxWorker('spreadsheet parse timed out'); }, 20000);
						xlsxPending[id] = { resolve: resolve, reject: reject, timer: timer };
						worker.postMessage(message);
					});
				});
			}

			// Resolves to { names, sheetHtml(name) -> Promise<html> } regardless of
			// whether the worker or the in-page fallback did the parsing.
			function openSpreadsheet(rawXlsxB64) {
				return xlsxWorkerCall({ op: 'open', b64: rawXlsxB64 }).then(function(res) {
					var bookId = res.book;
					return {
						names: res.names || [],
						sheetHtml: function(name) {
							return xlsxWorkerCall({ op: 'sheet', book: bookId, name: name }).then(function(r) { return r.html; });
						}
					};
				}, function(err) {
					if (!err || !err.workerUnavailable) throw err;
					if (window.waDiagNative) { try { window.waDiagNative('doc: spreadsheet worker unavailable (' + err.message + '); parsing in page'); } catch (e) {} }
					return ensureXLSXLoaded().then(function() {
						// SheetJS auto-detects the real format from the bytes (OOXML zip for
						// .xlsx, binary OLE2/BIFF for legacy .xls, or plain text for .csv), so
						// one code path previews all three.
						var workbook = XLSX.read(rawXlsxB64, { type: 'base64', cellDates: true, sheetRows: XLSX_PREVIEW_MAX_ROWS });
						return {
							names: (workbook.SheetNames || []).slice(0, 100),
							sheetHtml: function(name) {
								return Promise.resolve(XLSX.utils.sheet_to_html(workbook.Sheets[name], { id: 'wa-xlsx-table' }));
							}
						};
					});
				});
			}

			// Render a parsed spreadsheet workbook (from the bundled SheetJS library) as an
			// HTML table, with a sheet-switcher tab bar when the workbook has multiple sheets.
			function renderSpreadsheetPreview(book, activeSheetName) {
				var sheetNames = (book && book.names) || [];
				if (!sheetNames.length) {
					renderCardFallback('This spreadsheet has no readable sheets.');
					return;
				}
				var activeName = (activeSheetName && sheetNames.indexOf(activeSheetName) !== -1) ? activeSheetName : sheetNames[0];
				book.sheetHtml(activeName).then(function(rawHtml) {
					renderSpreadsheetSheet(book, sheetNames, activeName, sanitizeSheetHtml(rawHtml));
				}).catch(function() {
					renderCardFallback('Unable to render an in-app preview for this spreadsheet. Click below to open it in your default application.');
				});
			}

			function renderSpreadsheetSheet(book, sheetNames, activeName, tableHtml) {
				var truncatedNote = (tableHtml.split('<tr').length - 1) >= XLSX_PREVIEW_MAX_ROWS - 1
					? '<div style="padding:6px 12px;font-size:11px;color:#8696a0;background:#202c33;border-top:1px solid #2a3942;flex-shrink:0;">Preview shows the first ' + (XLSX_PREVIEW_MAX_ROWS - 1) + ' rows. Open the file for the rest.</div>'
					: '';

				var tabsHtml = '';
				if (sheetNames.length > 1) {
					tabsHtml = '<div id="wa-xlsx-tabs" style="display:flex;gap:4px;padding:8px 12px;background:#202c33;border-bottom:1px solid #2a3942;overflow-x:auto;flex-shrink:0;">';
					for (var si = 0; si < sheetNames.length; si++) {
						var name = sheetNames[si];
						var active = name === activeName;
						var safeName = name.replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
						tabsHtml += '<button data-sheet="' + safeName + '" style="padding:5px 12px;border-radius:6px;font-size:11.5px;font-weight:500;cursor:pointer;white-space:nowrap;border:1px solid ' + (active ? '#00a884' : '#2a3942') + ';background:' + (active ? '#00a884' : 'transparent') + ';color:' + (active ? '#111b21' : '#8696a0') + ';">' + safeName + '</button>';
					}
					tabsHtml += '</div>';
				}

				var tableStyle = '<style>#wa-xlsx-table{border-collapse:collapse;width:100%;font-family:system-ui,-apple-system,sans-serif;font-size:12px;color:#e9edef;}#wa-xlsx-table td,#wa-xlsx-table th{border:1px solid #2a3942;padding:6px 10px;white-space:nowrap;}#wa-xlsx-table tr:nth-child(even){background:#182229;}#wa-xlsx-table tr:nth-child(odd){background:#111b21;}</style>';

				body.innerHTML = '<div style="width:100%;height:100%;display:flex;flex-direction:column;">' + tabsHtml +
					'<div style="flex:1;overflow:auto;background:#111b21;contain:content;overscroll-behavior:contain;">' + tableStyle + tableHtml + '</div>' + truncatedNote + '</div>';

				var tabsEl = document.getElementById('wa-xlsx-tabs');
				if (tabsEl) {
					var tabBtns = tabsEl.querySelectorAll('button');
					for (var bi2 = 0; bi2 < tabBtns.length; bi2++) {
						tabBtns[bi2].onclick = function() {
							renderSpreadsheetPreview(book, this.getAttribute('data-sheet'));
						};
					}
				}
			}

			// Render content according to file type
			if (isPdf) {
				var pdfSrc = ownedBlobUrl || blobUrl || '';
				if ((!pdfSrc || pdfSrc.indexOf('blob:') !== 0) && dataUri && dataUri.indexOf(';base64,') !== -1) {
					pdfSrc = 'data:application/pdf;base64,' + dataUri.split(';base64,')[1];
				}
				if (pdfSrc) {
					body.innerHTML = '<iframe src="' + pdfSrc + '" style="width:100%;height:100%;border:none;background:#525659;contain:content;" title="' + escapeHtml(filename) + '"></iframe>';
				} else {
					renderCardFallback();
				}
			} else if (ext === 'csv' || ext === 'xlsx' || ext === 'xls') {
				body.innerHTML = '<div style="color:#8696a0;font-size:13px;display:flex;align-items:center;gap:8px;">⏳ Loading spreadsheet preview...</div>';
				var rawXlsxB64 = (dataUri || '').indexOf(';base64,') !== -1 ? dataUri.split(';base64,')[1] : (dataUri || '');
				if (rawXlsxB64) {
					openSpreadsheet(rawXlsxB64).then(function(book) {
						renderSpreadsheetPreview(book);
					}).catch(function() {
						renderCardFallback('Unable to render an in-app preview for this spreadsheet. Click below to open it in your default application.');
					});
				} else {
					renderCardFallback();
				}
			} else if (ext === 'docx') {
				body.innerHTML = '<div style="color:#8696a0;font-size:13px;display:flex;align-items:center;gap:8px;">⏳ Loading Word preview...</div>';
				var uint8Doc = base64ToUint8Array(dataUri || '');
				if (uint8Doc) {
					var parsePromiseDoc = readZipEntryText(uint8Doc, 'word/document.xml');
					var timeoutPromiseDoc = new Promise(function(resolve) { setTimeout(function() { resolve(null); }, 1500); });
					Promise.race([parsePromiseDoc, timeoutPromiseDoc]).then(function(docXml) {
						if (docXml) {
							var docHtml = parseDocxToHtml(docXml);
							body.innerHTML = '' +
								'<div style="width:100%;height:100%;overflow-y:auto;padding:24px 16px;box-sizing:border-box;display:flex;justify-content:center;contain:content;overscroll-behavior:contain;background:#0c1317;">' +
								'  <div style="width:100%;max-width:760px;background:#ffffff;border-radius:6px;box-shadow:0 4px 20px rgba(0,0,0,0.5);padding:40px 48px;box-sizing:border-box;min-height:90%;">' +
								docHtml +
								'  </div>' +
								'</div>';
						} else {
							renderCardFallback();
						}
					}).catch(function() {
						renderCardFallback();
					});
				} else {
					renderCardFallback();
				}
			} else if (ext === 'doc') {
				renderCardFallback('Word 97-2003 Document (.doc). Click below to open in Microsoft Word or default application.');
			} else if (ext === 'pptx') {
				body.innerHTML = '<div style="color:#8696a0;font-size:13px;display:flex;align-items:center;gap:8px;">⏳ Loading PowerPoint preview...</div>';
				var uint8Ppt = base64ToUint8Array(dataUri || '');
				if (uint8Ppt) {
					var parsePromisePpt = Promise.all([
						readZipEntryText(uint8Ppt, 'ppt/slides/slide1.xml'),
						readZipEntryText(uint8Ppt, 'ppt/slides/slide2.xml'),
						readZipEntryText(uint8Ppt, 'ppt/slides/slide3.xml'),
						readZipEntryText(uint8Ppt, 'ppt/slides/slide4.xml'),
						readZipEntryText(uint8Ppt, 'ppt/slides/slide5.xml')
					]);
					var timeoutPromisePpt = new Promise(function(resolve) { setTimeout(function() { resolve(null); }, 1500); });
					Promise.race([parsePromisePpt, timeoutPromisePpt]).then(function(slides) {
						var validSlides = slides ? slides.filter(Boolean) : [];
						if (validSlides.length) {
							body.innerHTML = parsePptxToHtml(validSlides);
						} else {
							renderCardFallback();
						}
					}).catch(function() {
						renderCardFallback();
					});
				} else {
					renderCardFallback();
				}
			} else if (ext === 'ppt') {
				renderCardFallback('PowerPoint 97-2003 Presentation (.ppt). Click below to open in PowerPoint or default application.');
			} else if (ext === 'txt' || ext === 'rtf' || ext === 'log') {
				try {
					var rawTxtB64 = (dataUri || '').indexOf(';base64,') !== -1 ? (dataUri || '').split(';base64,')[1] : (dataUri || '');
					var binTxt = atob(rawTxtB64);
					var bytesTxt = new Uint8Array(binTxt.length);
					for (var ti = 0; ti < binTxt.length; ti++) bytesTxt[ti] = binTxt.charCodeAt(ti);
					var textContent = new TextDecoder('utf-8').decode(bytesTxt);
					body.innerHTML = '<div style="width:100%;height:100%;overflow:auto;padding:24px;box-sizing:border-box;background:#111b21;contain:content;overscroll-behavior:contain;color:#e9edef;font-family:monospace;font-size:13px;line-height:1.6;white-space:pre-wrap;">' +
						textContent.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;') +
						'</div>';
				} catch (e) {
					renderCardFallback();
				}
			} else {
				renderCardFallback();
			}

			overlay.appendChild(modal);
			document.body.appendChild(overlay);

			overlay.disposePreview = closeDocModal;
			window.addEventListener('pagehide', closeDocModal);
			function closeDocModal() {
				window.removeEventListener('pagehide', closeDocModal);
				overlay.disposePreview = null;
				body.replaceChildren();
				window.removeEventListener('keydown', onEsc);
				if (overlay.parentNode) overlay.parentNode.removeChild(overlay);
				if (ownedBlobUrl) {
					try { URL.revokeObjectURL(ownedBlobUrl); } catch (e) {}
					ownedBlobUrl = '';
				}
				dataUri = '';
				blobUrl = '';
				rawBlob = null;
				xlsxDisposed = true;
				resetXlsxWorker('preview closed');
				if (window.dismissStuckViewer) window.dismissStuckViewer();
			}

			document.getElementById('wa-btn-close-doc').onclick = closeDocModal;
			overlay.onclick = function(e) {
				if (e.target === overlay) closeDocModal();
			};

			document.getElementById('wa-btn-open-preview').onclick = triggerOpenSystem;

			var btnFolder = document.getElementById('wa-btn-folder-doc');
			if (btnFolder) {
				btnFolder.onclick = function() {
					if (window.openDownloadDirNative) window.openDownloadDirNative();
				};
			}

			document.getElementById('wa-btn-save-doc').onclick = function() {
				if (savedPath) {
					showFloatingToast('💾 File already saved: ' + filename);
					return;
				}
				function onSaved(p) {
					if (!p) return;
					savedPath = p;
					rememberDownload(p);
					if (btnFolder) btnFolder.style.display = '';
					if (window.__waMarkSaved) window.__waMarkSaved(filename);
					showFloatingToast('💾 Saved: ' + filename);
				}
				if (rawBlob && window.saveBlobToDiskChunked) {
					window.saveBlobToDiskChunked(rawBlob, filename).then(onSaved).catch(function() {});
				} else if (dataUri && window.saveDownloadedFileNative) {
					window.saveDownloadedFileNative(filename, dataUri).then(onSaved).catch(function() {});
				} else if ((ownedBlobUrl || blobUrl) && window.saveDownloadedFileNative) {
					fetch(ownedBlobUrl || blobUrl).then(function(r) { return r.blob(); }).then(function(b) {
						if (window.saveBlobToDiskChunked) return window.saveBlobToDiskChunked(b, filename);
						return new Promise(function(res) {
							var rd = new FileReader();
							rd.onloadend = function() { window.saveDownloadedFileNative(filename, rd.result).then(res); };
							rd.readAsDataURL(b);
						});
					}).then(onSaved).catch(function() {});
				}
			};

			var onEsc = function(e) {
				if (e.key === 'Escape' && e.isTrusted && !e._waViewerDismiss) {
					closeDocModal();
				}
			};
			window.addEventListener('keydown', onEsc);
		}
		window.showInAppDocModal = showInAppDocModal;

		// Intercept URL.createObjectURL to catch decrypted PDF/document blobs directly
		var origCreateObjectURL = URL.createObjectURL;
		URL.createObjectURL = function(blob) {
			var url = origCreateObjectURL.apply(this, arguments);
			try {
				var bType = (blob && blob.type) ? blob.type.toLowerCase() : '';
				var isDocBlob = bType.indexOf('pdf') >= 0 || bType.indexOf('officedocument') >= 0 ||
					bType.indexOf('msword') >= 0 || bType.indexOf('ms-excel') >= 0 ||
					bType.indexOf('spreadsheet') >= 0 || bType.indexOf('wordprocessing') >= 0 ||
					bType === 'text/csv' || bType === 'text/plain' ||
					(blob && (blob.type === 'application/octet-stream' || bType === '') && isRecentPDFIntent());

				if (blob && isDocBlob && !isRecentUpload() && !isRecentExplicitDownload()) {
					var name = resolveDownloadFilename(lastClickedDocName, '') || 'document';
					if (!name.includes('.')) {
						if (bType.indexOf('pdf') >= 0) name += '.pdf';
						else if (bType.indexOf('sheet') >= 0 || bType.indexOf('excel') >= 0) name += '.xlsx';
						else if (bType.indexOf('word') >= 0) name += '.docx';
						else name += '.pdf';
					}
					// Loop guard. Dismissing WhatsApp's own viewer can make it
					// re-create the attachment blob, which re-entered this
					// interceptor and re-opened the preview window in a loop.
					// The same document is only auto-previewed once per window;
					// a fresh user click resets the intent and is honoured again.
					if (name === lastDocPreviewName && (Date.now() - lastDocPreviewAt) < docPreviewCooldownMs) {
						waDiag('doc', 'loop guard: skipped re-preview of ' + name + ' after ' + (Date.now() - lastDocPreviewAt) + 'ms');
						// A background re-open, never a user action: a real click
						// clears the guard above. Recorded (not shown) so a
						// "preview did nothing" report carries the reason.
						if (window.__waNote) window.__waNote('doc preview', 'suppressed duplicate re-open of ' + name);
						return url;
					}
					lastDocPreviewName = name;
					lastDocPreviewAt = Date.now();
					waDiag('doc', 'previewing ' + name + ' (type=' + bType + ', ' + blob.size + 'B)');
					var isPdf = name.toLowerCase().endsWith('.pdf');
					var previewBlob = isPdf ? blob.slice(0, blob.size, 'application/pdf') : blob;
					var ownedBlobUrl = isPdf ? origCreateObjectURL(previewBlob) : '';
					previewAttachment(name, blob, ownedBlobUrl);
				} else if (blob && isDocBlob) {
					// The preview was suppressed, and the two reasons look
					// identical to the user: WhatsApp's own viewer appears and
					// ours never does (#70). Record which guard won so a report
					// carries the answer instead of needing another round trip.
					var skipReason = isRecentUpload() ? 'recent upload' : 'explicit download';
					waDiag('doc', 'preview skipped for ' + (blob.type || 'unknown type') + ' (' + skipReason + ')');
					if (window.__waNote) window.__waNote('doc preview', 'suppressed by ' + skipReason);
				}
			} catch (e) {}
			return url;
		};

		function handleBlobDocumentPreview(blobUrl) {
			var name = resolveDownloadFilename(lastClickedDocName, '') || 'document.pdf';
			fetch(blobUrl)
				.then(function(res) { return res.blob(); })
				.then(function(blob) {
					var isPdf = name.toLowerCase().endsWith('.pdf');
					var previewBlob = isPdf ? blob.slice(0, blob.size, 'application/pdf') : blob;
					var ownedBlobUrl = isPdf ? origCreateObjectURL(previewBlob) : '';
					previewAttachment(name, blob, ownedBlobUrl);
				})
				.catch(function(err) {
					console.error('Error handling blob preview:', err);
				});
		}

		// Intercept window.open for Blob URLs (PDF/Document previews) and external URLs
		var origWindowOpen = window.open;
		window.open = function(url, target, features) {
			if (url && typeof url === 'string') {
				if (url.indexOf('blob:') === 0) {
					handleBlobDocumentPreview(url);
					return null;
				}
				try {
					var parsed = new URL(url, window.location.href);
					if (!parsed.hostname.endsWith('whatsapp.com') && !parsed.hostname.endsWith('whatsapp.net') && (parsed.protocol === 'http:' || parsed.protocol === 'https:')) {
						if (window.openExternalLink) {
							window.openExternalLink(parsed.href);
							return null;
						}
					}
				} catch(err) {}
			}
			return origWindowOpen.apply(this, arguments);
		};

		// Zoom Keyboard Shortcuts (Cmd + / Cmd - / Cmd 0)
		waRunModule('zoom-shortcuts', function() {
			var currentZoom = 1.0;
			window.addEventListener('keydown', function(e) {
				if (e.metaKey || e.ctrlKey) {
					if (e.key === '=' || e.key === '+') {
						e.preventDefault();
						currentZoom = Math.min(currentZoom + 0.1, 2.0);
						document.body.style.zoom = currentZoom;
					} else if (e.key === '-') {
						e.preventDefault();
						currentZoom = Math.max(currentZoom - 0.1, 0.6);
						document.body.style.zoom = currentZoom;
					} else if (e.key === '0') {
						e.preventDefault();
						currentZoom = 1.0;
						document.body.style.zoom = currentZoom;
					}
				}
			});
		});

		// Dock Badge Unread Count Synchronizer
		waRunModule('dock-badge', function() {
			var lastBadge = null;
			function syncBadge() {
				var title = document.title || '';
				var match = title.match(/\(([^)]+)\)/);
				var badge = match ? match[1] : '';
				if (badge !== lastBadge) {
					lastBadge = badge;
					// Read by the account dock when a switch starts: the outgoing
					// account's unread snapshot is recorded natively at that exact
					// moment, so the chip hint never needs background polling.
					window.__waDockLastBadge = badge;
					if (window.updateDockBadge) {
						window.updateDockBadge(badge);
					}
				}
			}
			function observeBadge() {
				syncBadge();
				if (!document.head) return;
				new MutationObserver(syncBadge).observe(document.head, {
					childList: true, characterData: true, subtree: true
				});
			}
			if (document.head) observeBadge();
			else document.addEventListener('DOMContentLoaded', observeBadge, { once: true });
		});

		// Memory Optimization: Idle Garbage Collection
		waRunModule('memory-opt', function() {
			var releaseTimer = null;
			document.addEventListener('visibilitychange', function() {
				clearTimeout(releaseTimer);
				if (!document.hidden) return;
				lastClickedDocName = '';
				lastDocumentIntentAt = 0;
				if (__WA_GOOS === 'darwin') return;
				// Wait a bit longer than a quick alt-tab before trimming memory, so briefly
				// switching windows doesn't repeatedly trigger native working-set trims.
				releaseTimer = setTimeout(function() {
					if (typeof window.gc === 'function') window.gc();
					if (window.releaseMemoryNative) window.releaseMemoryNative();
				}, 5000);
			});
		});

		// Idle Memory Reload: the renderer holds every media item the page has
		// decoded, so a long session ends up with gigabytes that only a page load
		// hands back (a memory-cache purge reclaims roughly 6%). The native side
		// reloads while the window is off screen and asks here first, because only
		// the page knows whether a reload would interrupt something the user
		// started.
		waRunModule('idle-reload', function() {
			// Everything that means "the page is busy with the user's data". A
			// reload through any of these would throw that work away.
			var IDLE_RELOAD_BUSY_SELECTOR = '[role="progressbar"], [aria-busy="true"], progress, ' +
				'[data-testid*="progress" i], [data-testid="document-preview"], ' +
				'[data-animate-modal-popup="true"]';

			// Returns "" when a reload is safe, or a short reason why it is not.
			// The reason exists because a bare false is unactionable: the native
			// log could only say "the page refused", which is true of a dozen
			// different situations, and a report of "the memory never came back"
			// could not be told apart from "the app was still loading". Only the
			// page knows which condition tripped, so it has to be the one to say.
			function idleReloadRefusalReason() {
				try {
					// Belt and braces: the native side already checked, but the page
					// must never be the one that decides it is safe to reload while
					// the user is looking at it.
					if (!document.hidden) return 'the window is not hidden';
					if (navigator.onLine === false) return 'the browser reports offline';
					if (isRecentUpload()) return 'an upload started recently';
					if (window.__waTransfers || document.getElementById('wa-doc-modal-overlay')) return 'a document is active';
					if (Array.from(document.querySelectorAll('video,audio')).some(function(m) { return !m.paused; })) return 'playing media';
					if (document.querySelector('[data-icon="call-end"], [data-testid="media-viewer"]')) return 'media is active';
					var draft = document.querySelector('footer [contenteditable="true"]');
					if (draft && draft.textContent.trim()) return 'unsent draft';
					if (document.querySelector(IDLE_RELOAD_BUSY_SELECTOR)) return 'a progress indicator or open dialog is on screen';
					// A page that has not finished loading, or that is sitting on the
					// linking screen, has nothing worth reclaiming.
					if (!document.getElementById('pane-side')) return 'the chat list is not loaded (still starting up, or not signed in)';
					if (window.__waSessionState !== 'signed-in') return 'the session state is not confirmed signed-in';
					if (!window.__waSessionStableSince || (Date.now() - window.__waSessionStableSince) < 60000) return 'the signed-in session has not been stable for one minute';
					return '';
				} catch (e) {
					return 'the check threw: ' + e;
				}
			}
			window.waIdleReloadRefusalReason = idleReloadRefusalReason;
			window.waIdleReloadAllowed = function() {
				return idleReloadRefusalReason() === '';
			};
		});

		// Session watch: tell the native side when this account's session
		// appears or disappears, so "I was thrown back to the QR code" leaves a
		// line in wa_session.log. The native side writes only on a CHANGE, so
		// the steady-state cost is two selector lookups every five seconds and
		// no bridge call. Top frame only: the script is injected in every frame.
		waRunModule('session-watch', function() {
			if (window.top !== window || typeof window.reportSessionStateNative !== 'function') return;
			var lastSessionState = '';
			function report(state, detail) {
				try { window.reportSessionStateNative(state, detail || ''); } catch (e) {}
			}
			function sessionState() {
				if (document.getElementById('pane-side') || document.querySelector('[data-testid="chat-list"], #side [role="grid"]')) return 'signed-in';
				if (document.querySelector('div[data-ref] canvas, canvas[aria-label*="QR"], canvas[aria-label*="qr"]')) return 'signed-out';
				return ''; // still loading, or a screen that is neither
			}
			// Read only on the signed-out page, which holds no chat content:
			// WhatsApp's own notice ("A database error occurred...") is the
			// best available hint for why the session went away.
			function signedOutDetail() {
				try {
					var notice = document.querySelector('[role="dialog"], [data-animate-modal-popup="true"]');
					return notice ? String(notice.textContent || '').replace(/\s+/g, ' ').slice(0, 160) : '';
				} catch (e) {
					return '';
				}
			}
			var readyReported = false;
			function checkSessionState() {
				var state = sessionState();
				if (!state) {
					window.__waSessionStableSince = 0;
					return;
				}
				if (state === lastSessionState) {
					if (state === 'signed-in' && !window.__waSessionStableSince) window.__waSessionStableSince = Date.now();
					return;
				}
				if (state === 'signed-in' && !readyReported) {
					readyReported = true;
					readyObserver.disconnect();
					waDiag('startup', 'chat-list-ready-ms=' + Math.round(performance.now()));
				}
				lastSessionState = state;
				window.__waSessionState = state;
				window.__waSessionStableSince = state === 'signed-in' ? Date.now() : 0;
				window.dispatchEvent(new Event('wa-session-change'));
				report(state, state === 'signed-out' ? signedOutDetail() : '');
			}
			report('page-load', '');
			// Bound startup observation and coalesce DOM changes into one check per frame.
			var pendingReadyFrame = false;
			var readyObserver = new MutationObserver(function() {
				if (pendingReadyFrame || readyReported) return;
				pendingReadyFrame = true;
				requestAnimationFrame(function() {
					pendingReadyFrame = false;
					if (document.getElementById('pane-side')) checkSessionState();
				});
			});
			readyObserver.observe(document, { childList: true, subtree: true });
			setTimeout(function() { readyObserver.disconnect(); }, 30000);
			setTimeout(checkSessionState, 1500);
			var sessionTimer;
			function monitorSession() {
				clearTimeout(sessionTimer);
				checkSessionState();
				sessionTimer = setTimeout(monitorSession, document.hidden && lastSessionState === 'signed-in' ? 20000 : 5000);
			}
			document.addEventListener('visibilitychange', monitorSession);
			window.addEventListener('online', monitorSession);
			sessionTimer = setTimeout(monitorSession, 5000);
		});

		// Debounced window resize persistence
		waRunModule('window-resize', function() {
			var resizeTimer = null;
			window.addEventListener('resize', function() {
				clearTimeout(resizeTimer);
				resizeTimer = setTimeout(function() {
					if (window.saveWindowStateNative) {
						var w = window.outerWidth || window.innerWidth;
						var h = window.outerHeight || window.innerHeight;
						if (w && h) {
							window.saveWindowStateNative(Math.round(w), Math.round(h));
						}
					}
				}, 500);
			});
		});

		// Floating HUD Toast for User Feedback. Optional action renders a
		// clickable button inside the toast (e.g. "Open folder" after a
		// download); the toast then stays interactive for a few seconds longer.
		function showFloatingToast(msg, action) {
			var toast = document.getElementById('wa-hud-toast');
			if (!toast) {
				toast = document.createElement('div');
				toast.id = 'wa-hud-toast';
				toast.setAttribute('role', 'status');
				toast.setAttribute('aria-live', 'polite');
				toast.style.cssText = 'position:fixed;top:16px;left:50%;transform:translateX(-50%);background:#172a32;color:#f4faf8;border:1px solid #365059;border-radius:12px;padding:11px 16px;font:500 13px/1.4 -apple-system,system-ui,sans-serif;z-index:2147483647;box-shadow:0 4px 16px #0003;opacity:0;display:flex;align-items:center;gap:12px;max-width:min(86vw,480px);';
				if (!window.matchMedia || !window.matchMedia('(prefers-reduced-motion: reduce)').matches) toast.style.transition = 'opacity 150ms, transform 150ms';
				var parent = document.body || document.documentElement;
				if (parent) parent.appendChild(toast);
			}
			if (!toast) return;
			var currentParent = document.body || document.documentElement;
			if (currentParent && toast.parentNode !== currentParent) {
				currentParent.appendChild(toast);
			} else if (currentParent && currentParent.lastElementChild !== toast) {
				currentParent.appendChild(toast);
			}
			toast.textContent = '';
			toast.style.pointerEvents = 'none';
			var label = document.createElement('span');
			label.textContent = msg;
			label.style.cssText = 'white-space:nowrap;overflow:hidden;text-overflow:ellipsis;';
			toast.appendChild(label);
			if (action && action.label && typeof action.onClick === 'function') {
				toast.style.pointerEvents = 'auto';
				var btn = document.createElement('button');
				btn.textContent = action.label;
				btn.style.cssText = 'background:#00a884;color:#111b21;border:none;padding:3px 10px;border-radius:12px;font-size:11px;font-weight:700;cursor:pointer;flex-shrink:0;';
				btn.onclick = function(e) {
					e.stopPropagation();
					action.onClick();
					toast.style.opacity = '0';
				};
				toast.appendChild(btn);
			}
			toast.style.opacity = '1';
			toast.style.transform = 'translateX(-50%) translateY(4px)';
			clearTimeout(toast._timer);
			toast._timer = setTimeout(function() {
				toast.style.opacity = '0';
				toast.style.transform = 'translateX(-50%) translateY(0)';
				toast.style.pointerEvents = 'none';
				toast.replaceChildren();
			}, action ? 6000 : 2500);
		}
		window.showFloatingToast = showFloatingToast;

		// Issue reporter: page errors are buffered locally (never uploaded),
		// and the Control Center offers a one-click pre-filled GitHub issue.
		// Nothing leaves the machine until the user presses Report — the
		// browser then shows the composed issue for review before submitting.
		waRunModule('diagnostics-buffer', function() {
			window.__waMeta = { ver: '__WA_APP_VERSION__', platform: '` + runtime.GOOS + `' };

			var waErrBuf = [];
			function waPushErr(kind, msg) {
				msg = String(msg || 'unknown error').slice(0, 200);
				var last = waErrBuf[waErrBuf.length - 1];
				if (last && last.m === msg) { last.n++; return; }
				waErrBuf.push({ k: kind, m: msg, n: 1 });
				if (waErrBuf.length > 25) waErrBuf.shift();
			}
			// Deliberate decisions that changed what the user saw, as opposed to
			// errors. A report saying "the document preview did nothing" is only
			// actionable if it also says the loop guard suppressed the re-open,
			// so these travel with the report instead of living only in the
			// debug log the reporter has to know how to switch on.
			var waNotes = [];
			window.__waNote = function(kind, msg) {
				try {
					msg = String(kind) + ': ' + String(msg == null ? '' : msg).slice(0, 200);
					var last = waNotes[waNotes.length - 1];
					if (last && last.m === msg) { last.n++; return; }
					waNotes.push({ m: msg, n: 1 });
					if (waNotes.length > 25) waNotes.shift();
				} catch (e) {}
			};
			window.addEventListener('error', function(e) {
				var src = '';
				try { src = String(e.filename || '').split('/').pop(); } catch (x) {}
				waPushErr('error', (e.message || 'unknown') + ' @ ' + (src || '?') + ':' + (e.lineno || '?'));
			}, true);
			window.addEventListener('unhandledrejection', function(e) {
				var r = e.reason;
				waPushErr('unhandled', String((r && (r.stack || r.message)) || r).slice(0, 200));
			});

			function resolveMaybe(v) {
				if (v && typeof v.then === 'function') return v;
				return Promise.resolve(v);
			}
			window.openIssueReporter = function(crashTail) {
				var meta = window.__waMeta || { ver: '?', platform: '?' };
				var lines = ['WhatsApp Desk v' + meta.ver + ' (' + meta.platform + ')', ''];
				if (waErrBuf.length) {
					lines.push('Recent page errors:');
					waErrBuf.slice(-8).forEach(function(e) {
						lines.push('- [' + e.k + '] ' + e.m + (e.n > 1 ? ' (x' + e.n + ')' : ''));
					});
					lines.push('');
				} else {
					lines.push('No page errors captured.');
					lines.push('');
				}
				if (waNotes.length) {
					lines.push('Feature notes:');
					waNotes.slice(-8).forEach(function(e) {
						lines.push('- ' + e.m + (e.n > 1 ? ' (x' + e.n + ')' : ''));
					});
					lines.push('');
				}
				if (crashTail) {
					var fence = String.fromCharCode(96, 96, 96);
					lines.push('Crash log tail:');
					lines.push(fence);
					lines.push(String(crashTail).slice(0, 1200));
					lines.push(fence);
				}
				lines.push('_Submitted from the in-app reporter — please add steps to reproduce._');
				var url = 'https://github.com/vianziro/Whatsapp-Dekstop/issues/new' +
					'?title=' + encodeURIComponent('Report v' + meta.ver + ' (' + meta.platform + '): ') +
					'&body=' + encodeURIComponent(lines.join('\n').slice(0, 2500)) +
					'&labels=' + encodeURIComponent('bug');
				if (window.openExternalLink) window.openExternalLink(url);
				if (window.markCrashNotifiedNative) {
					try { resolveMaybe(window.markCrashNotifiedNative()); } catch (e) {}
				}
			};
			window.reportIssueNow = function() {
				if (window.getPendingCrashNative) {
					try {
						resolveMaybe(window.getPendingCrashNative()).then(function(t) {
							window.openIssueReporter(t || '');
						});
						return;
					} catch (e) {}
				}
				window.openIssueReporter('');
			};

			// Startup nudge, once per crash: offer reporting instead of nagging.
			setTimeout(function() {
				if (!window.getPendingCrashNative || typeof showFloatingToast !== 'function') return;
				try {
					resolveMaybe(window.getPendingCrashNative()).then(function(tail) {
						if (!tail) return;
						showFloatingToast('⚠️ Previous session crashed — tap to report', {
							label: 'Report',
							onClick: function() { window.reportIssueNow(); }
						});
					});
				} catch (e) {}
			}, 10000);
		});

		// Privacy Mode Toggle (Cmd + Shift + P)
		waRunModule('privacy-mode', function() {
			var isPrivacyActive = false;
			var styleEl = document.createElement('style');
			styleEl.id = 'whatsapp-privacy-style';
			// PRIVACY STRATEGY: text and previews use authentic visual blur
			// (filter: blur(6px)), not opaque gray redaction blocks.
			// Chat-list timestamps are private too and reveal with their row.
			// Full set of chat list container selectors ensures instant auto-unblur
			// on hover across all modern WhatsApp Web DOM structures.
			styleEl.textContent = [
				// Layer 1: names + previews in the chat list, hover row/item to peek.
				// Chat-list timestamps are included in this blur layer.
				// Covers #side generally (including Archived chats drawer & filtered views)
				// as well as #pane-side and modern aria/data-testid containers.
				'.privacy-mode [data-wa-privacy-chat-row="1"] span,',
				'.privacy-mode [data-wa-privacy-chat-row="1"] ._ak8q,',
				'.privacy-mode [data-wa-privacy-chat-row="1"] ._ak8k,',
				'.privacy-mode [data-wa-privacy-archived-row="1"] span,',
				'.privacy-mode [data-wa-privacy-archived-row="1"] ._ak8q,',
				'.privacy-mode [data-wa-privacy-archived-row="1"] ._ak8k',
				'{ filter: blur(6px) !important; transition: filter 0.15s ease-out !important; }',
				// The Archived view explanation is UI guidance, not private chat data.
				'.privacy-mode [data-wa-privacy-archived-info="1"],',
				'.privacy-mode [data-wa-privacy-archived-info="1"] *',
				'{ filter: none !important; }',
				'.privacy-mode [data-wa-privacy-archive-control="1"],',
				'.privacy-mode [data-wa-privacy-archive-control="1"] *',
				'{ filter: none !important; }',
				'.privacy-mode.blur-avatars [data-wa-privacy-avatar="1"]',
				'{ filter: blur(12px) !important; transition: filter 0.15s ease-out !important; }',
				'.privacy-mode.blur-avatars [data-wa-privacy-archived-row="1"] img,',
				'.privacy-mode.blur-avatars [data-wa-privacy-archived-row="1"] image,',
				'.privacy-mode.blur-avatars [data-wa-privacy-archived-row="1"] ._ak8h,',
				'.privacy-mode.blur-avatars [data-wa-privacy-archived-row="1"] [data-testid*="avatar" i],',
				'.privacy-mode.blur-avatars [data-wa-privacy-archived-row="1"] [data-testid="default-user"],',
				'.privacy-mode.blur-avatars [data-wa-privacy-archived-row="1"] [data-icon="default-user"],',
				'.privacy-mode.blur-avatars [data-wa-privacy-archived-row="1"] [data-icon="default-group"],',
				'.privacy-mode.blur-avatars [data-wa-privacy-archived-row="1"] svg[viewBox="0 0 49 49"]',
				'{ filter: blur(12px) !important; transition: filter 0.15s ease-out !important; }',
				// Hovering any row or container restores its contents instantly.
				'.privacy-mode [data-wa-privacy-hover="1"] span,',
				'.privacy-mode [data-wa-privacy-hover="1"] ._ak8q,',
				'.privacy-mode [data-wa-privacy-hover="1"] ._ak8k,',
				'.privacy-mode [data-wa-privacy-reveal="1"]',
				'{ filter: none !important; }',
				// Layer 2: everything textual inside a message bubble.
				// Hovering the bubble restores the whole subtree.
				'.privacy-mode #main [data-testid="msg-container"] span:not([data-wa-time]),',
				'.privacy-mode #main .message-in span:not([data-wa-time]),',
				'.privacy-mode #main .message-out span:not([data-wa-time])',
				'{ filter: blur(6px) !important; transition: filter 0.15s ease-out !important; }',
				'.privacy-mode #main [data-testid="msg-container"]:hover span,',
				'.privacy-mode #main .message-in:hover span,',
				'.privacy-mode #main .message-out:hover span,',
				'.privacy-mode #main [data-testid="msg-container"] span:hover,',
				'.privacy-mode #main .message-in span:hover,',
				'.privacy-mode #main .message-out span:hover',
				'{ filter: none !important; }',
				// In-chat media previews hide with blur; cover the stable message row
				// too because document thumbnails and quoted media may sit outside the
				// older message-in/message-out wrappers.
				'.privacy-mode #main [data-testid="msg-container"] img:not([data-emoji]),',
				'.privacy-mode #main [data-testid="msg-container"] video,',
				'.privacy-mode #main [data-testid="msg-container"] canvas,',
				'.privacy-mode #main .message-in img:not([data-emoji]),',
				'.privacy-mode #main .message-in video,',
				'.privacy-mode #main .message-in canvas,',
				'.privacy-mode #main .message-out img:not([data-emoji]),',
				'.privacy-mode #main .message-out video,',
				'.privacy-mode #main .message-out canvas,',
				'.privacy-mode #main [role="row"] img:not([data-emoji]),',
				'.privacy-mode #main [role="row"] image,',
				'.privacy-mode #main [role="row"] video,',
				'.privacy-mode #main [role="row"] canvas,',
				'.privacy-mode #main [role="row"] iframe,',
				'.privacy-mode #main [role="row"] [style*="background-image"],',
				'.privacy-mode #main [role="row"] [data-testid="quoted-message"]',
				'{ filter: blur(12px) !important; transition: filter 0.15s ease-out !important; }',
				'.privacy-mode #main [data-testid="msg-container"]:hover img,',
				'.privacy-mode #main [data-testid="msg-container"]:hover video,',
				'.privacy-mode #main [data-testid="msg-container"]:hover canvas,',
				'.privacy-mode #main .message-in:hover img,',
				'.privacy-mode #main .message-in:hover video,',
				'.privacy-mode #main .message-in:hover canvas,',
				'.privacy-mode #main .message-out:hover img,',
				'.privacy-mode #main .message-out:hover video,',
				'.privacy-mode #main .message-out:hover canvas,',
				'.privacy-mode #main [role="row"]:hover img,',
				'.privacy-mode #main [role="row"]:hover image,',
				'.privacy-mode #main [role="row"]:hover video,',
				'.privacy-mode #main [role="row"]:hover canvas,',
				'.privacy-mode #main [role="row"]:hover iframe,',
				'.privacy-mode #main [role="row"]:hover [style*="background-image"],',
				'.privacy-mode #main [role="row"]:hover [data-testid="quoted-message"],',
				'.privacy-mode #main [data-testid="msg-container"] img:hover,',
				'.privacy-mode #main [data-testid="msg-container"] video:hover,',
				'.privacy-mode #main [data-testid="msg-container"] canvas:hover',
				'{ filter: none !important; }',
				// Stickers use dedicated containers (and canvases for animated stickers),
				// so they need their own blur layer instead of relying on photo selectors.
				'.privacy-mode #main [data-testid="sticker-container"],',
				'.privacy-mode #main [data-testid="animated-sticker"],',
				'.privacy-mode #main img[src*=".webp"][data-testid*="sticker" i]',
				'{ filter: blur(12px) !important; transition: filter 0.15s ease-out !important; }',
				'.privacy-mode #main [data-testid="sticker-container"]:hover,',
				'.privacy-mode #main [data-testid="sticker-container"]:hover *,',
				'.privacy-mode #main [data-testid="msg-container"]:hover [data-testid="sticker-container"],',
				'.privacy-mode #main [data-testid="msg-container"]:hover [data-testid="animated-sticker"],',
				'.privacy-mode #main [data-testid="msg-container"]:hover img[src*=".webp"][data-testid*="sticker" i],',
				'.privacy-mode #main .message-in:hover [data-testid="sticker-container"],',
				'.privacy-mode #main .message-in:hover [data-testid="animated-sticker"],',
				'.privacy-mode #main .message-in:hover img[src*=".webp"][data-testid*="sticker" i],',
				'.privacy-mode #main .message-out:hover [data-testid="sticker-container"],',
				'.privacy-mode #main .message-out:hover [data-testid="animated-sticker"],',
				'.privacy-mode #main .message-out:hover img[src*=".webp"][data-testid*="sticker" i],',
				'.privacy-mode #main [role="row"]:hover [data-testid="sticker-container"],',
				'.privacy-mode #main [role="row"]:hover [data-testid="animated-sticker"],',
				'.privacy-mode #main [role="row"]:hover img[src*=".webp"][data-testid*="sticker" i],',
				'.privacy-mode #main [data-testid="animated-sticker"]:hover,',
				'.privacy-mode #main img[src*=".webp"][data-testid*="sticker" i]:hover',
				'{ filter: none !important; }',
				// Layer 3: conversation header name/status, hover to reveal.
				'.privacy-mode #main header span:not([data-wa-time])',
				'{ filter: blur(6px) !important; transition: filter 0.15s ease-out !important; }',
				'.privacy-mode #main header:hover span,',
				'.privacy-mode #main header span:hover',
				'{ filter: none !important; }',
				// Layer 4: optional avatar blur (.blur-avatars on <html>).
				// Supports standard contacts, pinned chats, disappearing messages,
				// contacts posting a status (with status rings), archived chats,
				// and contacts with or without custom profile pictures (SVG/default user).
				'.privacy-mode.blur-avatars #side img,',
				'.privacy-mode.blur-avatars #side image,',
				'.privacy-mode.blur-avatars #side ._ak8h,',
				'.privacy-mode.blur-avatars #side [data-testid="default-user"],',
				'.privacy-mode.blur-avatars #side [data-icon="default-user"],',
				'.privacy-mode.blur-avatars #side [data-icon="default-group"],',
				'.privacy-mode.blur-avatars #side [data-icon="community-outline"],',
				'.privacy-mode.blur-avatars #side svg[viewBox="0 0 49 49"],',
				'.privacy-mode.blur-avatars #pane-side img,',
				'.privacy-mode.blur-avatars #pane-side image,',
				'.privacy-mode.blur-avatars #pane-side ._ak8h,',
				'.privacy-mode.blur-avatars #pane-side [data-testid="default-user"],',
				'.privacy-mode.blur-avatars [data-testid="chat-list"] img,',
				'.privacy-mode.blur-avatars [data-testid="chat-list"] image,',
				'.privacy-mode.blur-avatars [data-testid="chat-list"] ._ak8h,',
				'.privacy-mode.blur-avatars [data-testid="chat-list"] [data-testid="default-user"],',
				'.privacy-mode.blur-avatars div[aria-label="Chat list"] img,',
				'.privacy-mode.blur-avatars div[aria-label="Chat list"] image,',
				'.privacy-mode.blur-avatars div[aria-label="Chat list"] ._ak8h,',
				'.privacy-mode.blur-avatars div[aria-label*="Archived" i] img,',
				'.privacy-mode.blur-avatars div[aria-label*="Archived" i] image,',
				'.privacy-mode.blur-avatars div[aria-label*="Archived" i] ._ak8h,',
				'.privacy-mode.blur-avatars #main header img,',
				'.privacy-mode.blur-avatars #main header image,',
				'.privacy-mode.blur-avatars #main header ._ak8h,',
				'.privacy-mode.blur-avatars #main header [data-testid="default-user"],',
				'.privacy-mode.blur-avatars #main header [data-icon="default-user"],',
				'.privacy-mode.blur-avatars #main header svg[viewBox="0 0 49 49"],',
				'.privacy-mode.blur-avatars #main header div[role="button"]:first-child div.x1n2onr6.x16ye13r.x5lhr3w,',
				'.privacy-mode.blur-avatars #main .message-in img:not([data-emoji]),',
				'.privacy-mode.blur-avatars #main .message-in image,',
				'.privacy-mode.blur-avatars #main .message-in ._ak8h,',
				'.privacy-mode.blur-avatars #main .message-out img:not([data-emoji]),',
				'.privacy-mode.blur-avatars #main .message-out image,',
				'.privacy-mode.blur-avatars #main .message-out ._ak8h,',
				'.privacy-mode.blur-avatars #main [data-testid="msg-container"] ._ak8h,',
				'.privacy-mode.blur-avatars div[role="dialog"] ._ak8h,',
				'.privacy-mode.blur-avatars div[role="dialog"] img',
				'{ filter: blur(12px) !important; transition: filter 0.15s ease-out !important; }',
				// Sidebar avatar reveal is marker-based so a broad parent hover cannot
				// reveal avatars from neighboring chat rows.
				'.privacy-mode.blur-avatars #main header:hover img,',
				'.privacy-mode.blur-avatars #main header:hover image,',
				'.privacy-mode.blur-avatars #main header:hover ._ak8h,',
				'.privacy-mode.blur-avatars #main header:hover [data-testid="default-user"],',
				'.privacy-mode.blur-avatars #main header:hover svg[viewBox="0 0 49 49"],',
				'.privacy-mode.blur-avatars #main header img:hover,',
				'.privacy-mode.blur-avatars #main header image:hover,',
				'.privacy-mode.blur-avatars #main header ._ak8h:hover,',
				'.privacy-mode.blur-avatars #main header ._ak8h:hover *,',
				'.privacy-mode.blur-avatars #main header [data-testid="default-user"]:hover,',
				'.privacy-mode.blur-avatars #main header svg[viewBox="0 0 49 49"]:hover,',
				'.privacy-mode.blur-avatars #main .message-in:hover img,',
				'.privacy-mode.blur-avatars #main .message-in:hover image,',
				'.privacy-mode.blur-avatars #main .message-in:hover ._ak8h,',
				'.privacy-mode.blur-avatars #main .message-out:hover img,',
				'.privacy-mode.blur-avatars #main .message-out:hover image,',
				'.privacy-mode.blur-avatars #main .message-out:hover ._ak8h,',
				'.privacy-mode.blur-avatars div[role="dialog"] ._ak8h:hover,',
				'.privacy-mode.blur-avatars div[role="dialog"] img:hover',
				'{ filter: none !important; }',
				// Layer 5: fullscreen media viewer
				'.privacy-mode [data-testid="media-viewer"] img,',
				'.privacy-mode [data-testid="media-viewer"] video',
				'{ filter: blur(16px) !important; transition: filter 0.15s ease-out !important; }',
				'.privacy-mode [data-testid="media-viewer"]:hover img,',
				'.privacy-mode [data-testid="media-viewer"]:hover video',
				'{ filter: none !important; }',
				// Drag & drop visual feedback
				'.wa-drag-over { outline: 3px solid #00a884; outline-offset: -3px; }',
				'.wa-drag-over * { pointer-events: none; }'
			].join('\n');

			var activePrivacyHoverRow = null;
			// Elements the current hovered row had to un-blur inline. Tracked so
			// clearing touches only what was changed instead of scanning the whole
			// document for the marker on every row the cursor crosses.
			var privacyHoverOverrides = [];
			// Text in a hovered row is un-blurred by the [data-wa-privacy-hover]
			// CSS rules, so only media and avatar slots need an inline override -
			// their blur rules are anchored to #side / #pane-side ids, and an
			// inline !important is the only thing that reliably cancels those.
			var PRIVACY_HOVER_OVERRIDE_SELECTOR = 'img, image, ._ak8h, [data-wa-privacy-avatar="1"], [data-testid*="avatar" i], [data-testid="default-user"], [data-icon="default-user"], [data-icon="default-group"], [data-icon="community-outline"], svg[viewBox="0 0 49 49"]';
			var PRIVACY_ARCHIVED_LABEL_RE = /^(Archived|Diarsipkan|Archiviert|Archivio|Archiviati|Archivados?|Archivadas?|Архив|已归档|封存)\b/i;
			var PRIVACY_ARCHIVED_INFO_RE = /These chats stay archived when new messages are received|To change this experience, go to settings > chats on your phone|Obrolan ini tetap diarsipkan saat pesan baru diterima|Untuk mengubah pengalaman ini.*Pengaturan.*(Chat|Obrolan)/i;
			// Every chat-list row shape WhatsApp Web has used. Shared so the
			// per-pointer-event predicates can reject a container in one
			// selector match instead of scanning its subtree.
			var PRIVACY_ROW_SELECTOR = '[role="row"], [role="listitem"], [data-testid="cell-frame-container"], div[tabindex="-1"], div._ak8l';
			function privacyIsArchivedNavigationText(text) {
				return PRIVACY_ARCHIVED_LABEL_RE.test((text || '').replace(/\s+/g, ' ').trim());
			}
			function privacyIsArchivedInfoText(text) {
				return PRIVACY_ARCHIVED_INFO_RE.test((text || '').replace(/\s+/g, ' ').trim());
			}
			// Avatar slots are marked in two steps on purpose. Marking a row writes
			// attributes that change styles, and the geometry fallback below reads
			// layout back - so running both inside the row loop forced a full
			// style+layout flush per row. Probes are queued and run once all the
			// writes have landed.
			var privacyGeometryQueue = [];
			function markPrivacyAvatarTargets(row, avatarSelector) {
				var avatars = row.querySelectorAll(avatarSelector);
				for (var a = 0; a < avatars.length; a++) avatars[a].setAttribute('data-wa-privacy-avatar', '1');
				if (avatars.length) return;
				if (privacyGeometryQueue.indexOf(row) === -1) privacyGeometryQueue.push(row);
			}
			function flushPrivacyAvatarGeometry() {
				if (!privacyGeometryQueue.length) return;
				var queue = privacyGeometryQueue;
				privacyGeometryQueue = [];
				for (var q = 0; q < queue.length; q++) probePrivacyAvatarGeometry(queue[q]);
			}
			function probePrivacyAvatarGeometry(row) {
				if (!row || !row.getBoundingClientRect) return;
				// An earlier pass already located this row's slot, so there is
				// nothing left to measure.
				if (row.querySelector('[data-wa-privacy-avatar="1"]')) return;
				var rowRect = row.getBoundingClientRect();
				if (!rowRect || rowRect.width <= 0 || rowRect.height <= 0) return;
				// getComputedStyle is the most expensive read here, so the probe is
				// bounded per row. A row whose leading edge holds no background-image
				// slot is simply left unmarked, which is the pre-existing outcome for
				// exotic layouts too.
				var probes = 0;
				var visualCandidates = row.querySelectorAll('div, span, [role="img"]');
				for (var v = 0; v < visualCandidates.length && probes < 40; v++) {
					var visual = visualCandidates[v];
					var visualRect = visual.getBoundingClientRect ? visual.getBoundingClientRect() : null;
					if (!visualRect || visualRect.width < 28 || visualRect.height < 28 || visualRect.width > 96 || visualRect.height > 96) continue;
					if (Math.abs(visualRect.width - visualRect.height) > 18 || visualRect.left > rowRect.left + 96 || visualRect.top > rowRect.top + 24) continue;
					var backgroundImage = '';
					probes++;
					try { backgroundImage = window.getComputedStyle(visual).backgroundImage || ''; } catch (e) {}
					if (backgroundImage === '' || backgroundImage === 'none') continue;
					visual.setAttribute('data-wa-privacy-avatar', '1');
					return;
				}
				// WhatsApp renders initials as text inside a circular slot instead of an img.
				// The same geometry guard prevents the fallback from marking the row.
				var initials = row.querySelectorAll('span, div');
				for (var i = 0; i < initials.length && i < 40; i++) {
					var text = (initials[i].textContent || '').trim();
					if (!/^[A-Za-z0-9]{1,3}$/.test(text)) continue;
					var candidate = initials[i];
					for (var depth = 0; candidate && candidate !== row && depth < 5; depth++, candidate = candidate.parentElement) {
						var rect = candidate.getBoundingClientRect ? candidate.getBoundingClientRect() : null;
						if (!rect || rect.width < 28 || rect.height < 28 || rect.width > 96 || rect.height > 96) continue;
						if (Math.abs(rect.width - rect.height) > 18 || rect.left > rowRect.left + 96 || rect.top > rowRect.top + 24) continue;
						candidate.setAttribute('data-wa-privacy-avatar', '1');
						return;
					}
				}
			}
			function markPrivacyChatRows() {
				var roots = document.querySelectorAll('#side, #pane-side, [data-testid="chat-list"], div[aria-label="Chat list"]');
				var rowSelector = '[role="row"], [role="listitem"], [data-testid="cell-frame-container"], div._ak8l';
				var avatarSelector = 'img, image, ._ak8h, [data-testid="default-user"], [data-testid*="avatar" i], [data-icon="default-user"], [data-icon="default-group"], svg[viewBox="0 0 49 49"]';
				for (var r = 0; r < roots.length; r++) {
					var rows = roots[r].querySelectorAll(rowSelector);
					for (var i = 0; i < rows.length; i++) {
						var row = rows[i];
						var rowText = (row.textContent || '').trim();
						if (privacyIsArchivedNavigationText(rowText) || row.querySelector('[data-icon*="archive" i], [data-testid*="archive" i], [aria-label*="archiv" i], [aria-label*="diarsip" i]')) continue;
						if (row.querySelectorAll('span').length < 2 &&
							!row.matches('[data-testid="cell-frame-container"], div._ak8l')) continue;
						row.setAttribute('data-wa-privacy-chat-row', '1');
						markPrivacyAvatarTargets(row, avatarSelector);
					}
				}
				var archivedLabels = document.querySelectorAll('#side span, #pane-side span, #side [role="button"], #pane-side [role="button"]');
				for (var l = 0; l < archivedLabels.length; l++) {
					var label = archivedLabels[l];
					if (!privacyIsArchivedNavigationText(label.textContent)) continue;
					var labelParent = label;
					for (var depth = 0; labelParent && depth < 8; depth++, labelParent = labelParent.parentElement) {
						if (!privacyIsArchivedNavigationText(labelParent.textContent)) continue;
						if (labelParent.clientHeight >= 40 || labelParent.querySelector('[data-icon*="archive" i], [data-testid*="archive" i]')) {
							labelParent.removeAttribute('data-wa-privacy-chat-row');
							labelParent.setAttribute('data-wa-privacy-archive-control', '1');
							break;
						}
					}
				}
				var archiveNodes = document.querySelectorAll('[data-icon*="archive" i], [data-testid*="archive" i], [aria-label*="archiv" i], [aria-label*="diarsip" i]');
				for (var n = 0; n < archiveNodes.length; n++) {
					var control = archiveNodes[n];
					while (control && control !== document.body) {
						var controlText = (control.textContent || '').trim();
						if (privacyIsArchivedNavigationText(controlText)) {
							control.removeAttribute('data-wa-privacy-chat-row');
							control.setAttribute('data-wa-privacy-archive-control', '1');
							break;
						}
						control = control.parentElement;
					}
				}
				flushPrivacyAvatarGeometry();
			}
			function forceArchivedControlVisible() {
				// Resolve every target first, then write. The resolved step reads
				// layout (getBoundingClientRect) and the write step invalidates it,
				// so interleaving the two flushed style+layout once per candidate.
				var labels = document.querySelectorAll('[data-wa-privacy-archive-control="1"]');
				var targets = [];
				for (var i = 0; i < labels.length; i++) {
					if (!privacyIsArchivedNavigationText(labels[i].textContent)) continue;
					var control = labels[i];
					for (var depth = 0; control && depth < 10; depth++, control = control.parentElement) {
						var rect = control.getBoundingClientRect ? control.getBoundingClientRect() : null;
						var isRow = control.matches && control.matches(PRIVACY_ROW_SELECTOR);
						if (!isRow && (!rect || rect.height < 40 || rect.width < 200)) continue;
						targets.push({ node: control, deep: true });
						break;
					}
				}
				var archiveIcons = document.querySelectorAll('[data-icon*="archive" i], [data-testid*="archive" i], [aria-label*="archiv" i], [aria-label*="diarsip" i]');
				for (var a = 0; a < archiveIcons.length; a++) {
					var icon = archiveIcons[a];
					var iconRow = icon.closest && icon.closest(PRIVACY_ROW_SELECTOR);
					if (iconRow && privacyIsArchivedNavigationText(iconRow.textContent)) {
						targets.push({ node: iconRow, deep: false });
					}
					if (icon.matches && (icon.matches('[data-icon*="archive" i]') || icon.matches('[data-testid*="archive" i]') || icon.matches('[aria-label*="archiv" i]') || icon.matches('[aria-label*="diarsip" i]'))) {
						targets.push({ node: icon, deep: true });
					}
				}
				for (var t = 0; t < targets.length; t++) {
					var node = targets[t].node;
					node.removeAttribute('data-wa-privacy-chat-row');
					node.setAttribute('data-wa-privacy-archive-control', '1');
					node.style.setProperty('filter', 'none', 'important');
					if (!targets[t].deep) continue;
					var children = node.querySelectorAll('*');
					for (var c = 0; c < children.length; c++) children[c].style.setProperty('filter', 'none', 'important');
				}
			}
			function isPrivacySidebarControl(node) {
				if (!node || !node.matches) return false;
				// Already classified by a previous pass: cheapest possible answer.
				if (node.getAttribute && node.getAttribute('data-wa-privacy-archive-control') === '1') return true;
				// Only a row-scale node can be the Archived navigation entry, and
				// this predicate is asked of every ancestor on every pointer event.
				// Asking it of a container such as #pane-side meant reading the whole
				// chat list's text and running a subtree query per ancestor per
				// event - which is what made the list stutter under the cursor.
				if (!node.matches(PRIVACY_ROW_SELECTOR)) return false;
				var text = (node.textContent || '').trim();
				return privacyIsArchivedNavigationText(text) || !!node.querySelector('[data-icon*="archive" i], [data-testid*="archive" i], [aria-label*="archiv" i], [aria-label*="diarsip" i]');
			}
			function privacyChatListRootFromTarget(target) {
				var node = target && target.nodeType === 1 ? target : null;
				while (node && node !== document.body) {
					if (node.id === 'pane-side' || node.id === 'side' ||
						node.getAttribute('data-testid') === 'chat-list' ||
						node.getAttribute('aria-label') === 'Chat list' ||
						node.getAttribute('data-wa-privacy-archived-view') === '1' ||
						/(archiv|diarsip)/i.test(node.getAttribute('aria-label') || '')) return node;
					node = node.parentElement;
				}
				return null;
			}
			function privacyChatRowFromTarget(target) {
				if (isPrivacyArchivedInfo(target)) return null;
				var listRoot = privacyChatListRootFromTarget(target);
				var node = target && target.nodeType === 1 ? target : null;
				while (node && node !== listRoot && node !== document.body) {
					if (node.getAttribute && node.getAttribute('data-wa-privacy-archived-row') === '1') return node;
					if (isPrivacySidebarControl(node)) return null;
					if (node.matches && (node.matches('[role="row"]') ||
						node.matches('[role="listitem"]') ||
						node.matches('[data-testid="cell-frame-container"]') ||
						node.matches('div[tabindex="-1"]') ||
						node.matches('div._ak8l'))) return node;
					node = node.parentElement;
				}
				return null;
			}
			function isPrivacyArchivedInfo(target) {
				var node = target && target.nodeType === 1 ? target : null;
				while (node && node !== document.body) {
					if (node.getAttribute && node.getAttribute('data-wa-privacy-archived-info') === '1') return true;
					node = node.parentElement;
				}
				return false;
			}
			function clearPrivacyHoverRow() {
				if (activePrivacyHoverRow) activePrivacyHoverRow.removeAttribute('data-wa-privacy-hover');
				// Only the elements this row overrode are restored. A detached row
				// (WhatsApp recycled it without a matching mouseout) is harmless:
				// dropping its inline filter cannot affect what is on screen.
				for (var i = 0; i < privacyHoverOverrides.length; i++) {
					var el = privacyHoverOverrides[i];
					el.removeAttribute('data-wa-privacy-reveal');
					if (!isPrivacyArchivedInfo(el)) {
						el.style.removeProperty('filter');
						el.removeAttribute('data-wa-privacy-filter-overridden');
					}
				}
				privacyHoverOverrides = [];
				activePrivacyHoverRow = null;
			}
			function markPrivacyHoverRow(row) {
				if (activePrivacyHoverRow === row) return;
				clearPrivacyHoverRow();
				activePrivacyHoverRow = row;
				row.setAttribute('data-wa-privacy-hover', '1');
				var revealTargets = row.querySelectorAll(PRIVACY_HOVER_OVERRIDE_SELECTOR);
				for (var i = 0; i < revealTargets.length; i++) {
					if (isPrivacyArchivedInfo(revealTargets[i])) continue;
					revealTargets[i].setAttribute('data-wa-privacy-reveal', '1');
					revealTargets[i].style.setProperty('filter', 'none', 'important');
					revealTargets[i].setAttribute('data-wa-privacy-filter-overridden', '1');
					privacyHoverOverrides.push(revealTargets[i]);
				}
			}
			function updatePrivacyHoverFromTarget(target) {
				if (!privacyChatListRootFromTarget(target)) {
					clearPrivacyHoverRow();
					return;
				}
				var row = privacyChatRowFromTarget(target);
				if (row) markPrivacyHoverRow(row);
				else clearPrivacyHoverRow();
			}
			function markArchivedPrivacyViews() {
				var rowSelector = '[role="row"], [role="listitem"], [data-testid="cell-frame-container"], div[tabindex="-1"], div._ak8l';
				var avatarSelector = 'img, image, ._ak8h, [data-testid*="avatar" i], [data-testid="default-user"], [data-icon="default-user"], [data-icon="default-group"], svg[viewBox="0 0 49 49"]';
				function isArchivedChatRow(row) {
					if (!row || !row.querySelectorAll) return false;
					var text = (row.textContent || '').trim();
					if (!text || privacyIsArchivedNavigationText(text)) return false;
					var hasChatText = row.querySelectorAll('span').length >= 2;
					return hasChatText && (row.matches(rowSelector) || row.querySelector(avatarSelector));
				}
				function markRow(row) {
					if (!isArchivedChatRow(row)) return;
					row.setAttribute('data-wa-privacy-archived-row', '1');
					markPrivacyAvatarTargets(row, avatarSelector);
				}
				function markRowsInView(view) {
					var rows = view.querySelectorAll(rowSelector);
					for (var r = 0; r < rows.length; r++) markRow(rows[r]);
					var avatars = view.querySelectorAll(avatarSelector);
					for (var a = 0; a < avatars.length; a++) {
						var row = avatars[a].parentElement;
						while (row && row !== view) {
							if (isArchivedChatRow(row)) {
								markRow(row);
								break;
							}
							row = row.parentElement;
						}
					}
				}
				function markArchivedInfo(view) {
					var candidates = view.querySelectorAll('span, p, div');
					for (var i = 0; i < candidates.length; i++) {
						var candidate = candidates[i];
						var text = (candidate.textContent || '').replace(/\s+/g, ' ').trim();
						if (text.length < 40 || text.length > 240) continue;
						if (privacyIsArchivedInfoText(text)) {
							candidate.setAttribute('data-wa-privacy-archived-info', '1');
							candidate.style.setProperty('filter', 'none', 'important');
							var children = candidate.querySelectorAll('*');
							for (var c = 0; c < children.length; c++) children[c].style.setProperty('filter', 'none', 'important');
					}
				}
			}
				function privacyLooksLikeArchivedView(anchor) {
					if (!anchor || !anchor.matches) return false;
					if (anchor.getAttribute('data-wa-privacy-archived-view') === '1' ||
						anchor.matches('[aria-label*="archiv" i], [aria-label*="diarsip" i], [data-testid*="archiv" i], [role="heading"], h1, h2, h3')) return true;
					var parent = anchor;
					for (var depth = 0; parent && depth < 8; depth++, parent = parent.parentElement) {
						if (parent.querySelector && parent.querySelector('[data-icon*="back" i], [data-testid*="back" i], [aria-label*="back" i], [aria-label*="kembali" i]')) return true;
					}
					return false;
				}
				var anchors = document.querySelectorAll('[data-wa-privacy-archived-view="1"], [aria-label*="archiv" i], [aria-label*="diarsip" i], [data-testid*="archiv" i], [role="heading"], h1, h2, h3, #side span, #pane-side span');
				for (var i = 0; i < anchors.length; i++) {
					var anchor = anchors[i];
					var label = (anchor.getAttribute('aria-label') || '').trim();
					var text = (anchor.textContent || '').trim();
					if (!/(archiv|diarsip)/i.test(label) && !privacyIsArchivedNavigationText(text) && anchor.getAttribute('data-wa-privacy-archived-view') !== '1') continue;
					if ((anchor.matches('#side span, #pane-side span')) && !privacyLooksLikeArchivedView(anchor)) continue;
					var view = anchor;
					for (var depth = 0; view && depth < 8; depth++, view = view.parentElement) {
						var hasChatRows = view.querySelector && view.querySelector(rowSelector);
						var hasChatVisuals = view.querySelectorAll && view.querySelectorAll('img, image').length >= 2 && view.querySelectorAll('span').length >= 2;
						if (hasChatRows || hasChatVisuals) {
							view.setAttribute('data-wa-privacy-archived-view', '1');
							if (view.getAttribute('data-wa-privacy-archived-info-checked') !== '1') {
								markArchivedInfo(view);
								view.setAttribute('data-wa-privacy-archived-info-checked', '1');
							}
							markRowsInView(view);
							break;
						}
					}
				}
				flushPrivacyAvatarGeometry();
			}
			function scheduleArchivedPrivacyMark() {
				if (!isPrivacyActive) return;
				[0, 100, 300].forEach(function(delay) {
					setTimeout(function() {
						if (isPrivacyActive) markArchivedPrivacyViews();
					}, delay);
				});
			}
			document.addEventListener('click', function(e) {
				var target = e.target && e.target.closest ? e.target.closest('[data-icon*="archive" i], [data-testid*="archive" i], [aria-label*="archiv" i], [aria-label*="diarsip" i]') : null;
				if (target || isPrivacySidebarControl(e.target)) scheduleArchivedPrivacyMark();
			}, true);
			document.addEventListener('mouseover', function(e) { updatePrivacyHoverFromTarget(e.target); }, true);
			// Deliberately no mousemove handler. It fires on every pixel of travel,
			// and each call walked the ancestor chain asking whether each level was
			// the Archived entry. A passive scroll listener covers the one case it
			// was really needed for - the list moving under a stationary cursor -
			// at one attribute removal per frame instead of per pixel.
			var privacyScrollFrame = 0;
			document.addEventListener('scroll', function() {
				if (!isPrivacyActive || !activePrivacyHoverRow || privacyScrollFrame) return;
				if (!window.requestAnimationFrame) { clearPrivacyHoverRow(); return; }
				privacyScrollFrame = window.requestAnimationFrame(function() {
					privacyScrollFrame = 0;
					clearPrivacyHoverRow();
				});
			}, { passive: true, capture: true });
			document.addEventListener('mouseout', function(e) {
				var row = privacyChatRowFromTarget(e.target);
				if (row && (!e.relatedTarget || !row.contains(e.relatedTarget))) clearPrivacyHoverRow();
			}, true);
			var privacySidebarRefreshTimer = null;
			function schedulePrivacySidebarRefresh() {
				clearTimeout(privacySidebarRefreshTimer);
				privacySidebarRefreshTimer = setTimeout(function() {
					privacySidebarRefreshTimer = null;
					if (!isPrivacyActive) return;
					// WhatsApp's virtualized chat list mutates continuously while the
					// user scrolls, so this ran a full re-scan several times a second
					// during the gesture. Reschedule instead of dropping: the markers
					// must still land the moment the gesture ends, or a chat row could
					// stay readable.
					if (shouldPauseBackgroundWork()) {
						if (!document.hidden) schedulePrivacySidebarRefresh();
						return;
					}
					markPrivacyChatRows();
					markArchivedPrivacyViews();
					forceArchivedControlVisible();
				}, 100);
			}
			var privacySidebarObserver = new MutationObserver(function() {
				if (isPrivacyActive) schedulePrivacySidebarRefresh();
			});
			function observePrivacySidebar() {
				var side = document.getElementById('side') || document.getElementById('pane-side');
				if (side) privacySidebarObserver.observe(side, { childList: true, subtree: true });
			}
			observePrivacySidebar();

			function applyPrivacyMode(active, silent) {
				isPrivacyActive = !!active;
				// State lives on <html>, never on WhatsApp's mutable <body>.
				// All privacy selectors are descendant selectors, so they
				// match identically from the <html> ancestor.
				var rootEl = document.documentElement;
				if (!rootEl) return isPrivacyActive;
				if (isPrivacyActive) {
					if (!document.getElementById('whatsapp-privacy-style')) {
						var h = document.head || rootEl;
						if (h) h.appendChild(styleEl);
					}
					rootEl.classList.add('privacy-mode');
					markPrivacyChatRows();
					markArchivedPrivacyViews();
					forceArchivedControlVisible();
					observePrivacySidebar();
					if (!silent) showFloatingToast('🔒 Privacy Mode: Enabled');
				} else {
					rootEl.classList.remove('privacy-mode');
					if (!silent) showFloatingToast('🔓 Privacy Mode: Disabled');
				}
				return isPrivacyActive;
			}

			window.togglePrivacyMode = function() {
				// A manual toggle also cancels any pending auto-lock timer.
				return applyPrivacyMode(!isPrivacyActive, false);
			};
			window.isPrivacyModeActive = function() {
				return isPrivacyActive;
			};

			// "Blur profile photos" setting: gates the .blur-avatars layer.
			// Applied on <html> next to .privacy-mode; persisted natively.
			window.isBlurAvatars = function() {
				return !!(document.documentElement && document.documentElement.classList && document.documentElement.classList.contains('blur-avatars'));
			};

			// Timestamp sparing: tag short clock/day strings so the CSS above
			// can exclude them via :not([data-wa-time]). textContent never
			// forces layout; each span is visited once (__waTimeSeen); the
			// :not() selector keeps repeat runs cheap. Ticks at most every 3s,
			// only while privacy is on and the page is visible, so the steady
			// state cost is ~zero. Attribute writes don't trip the childList
			// observers, so this can't feed an observer loop.
			var WA_TIME_RE = /^(\d{1,2}:\d{2}(\s?(AM|PM))?|Today|Yesterday|Monday|Tuesday|Wednesday|Thursday|Friday|Saturday|Sunday|Hari ini|Kemarin|Senin|Selasa|Rabu|Kamis|Jumat|Sabtu|Minggu)$/i;
			function tagTimesIn(root) {
				if (!root || !root.querySelectorAll) return;
				var spans = root.querySelectorAll('span:not([data-wa-time])');
				var n = 0;
				for (var i = 0; i < spans.length && n < 250; i++) {
					var s = spans[i];
					if (s.__waTimeSeen) continue;
					s.__waTimeSeen = true;
					n++;
					try {
						var t = (s.textContent || '').trim();
						if (WA_TIME_RE.test(t)) s.setAttribute('data-wa-time', '1');
					} catch (e) {}
				}
			}
			setInterval(function() {
				if (!isPrivacyActive || shouldPauseBackgroundWork()) return;
				markPrivacyChatRows();
				markArchivedPrivacyViews();
				forceArchivedControlVisible();
				tagTimesIn(document.getElementById('main'));
				tagTimesIn(document.getElementById('side') || document.getElementById('pane-side'));
			}, 3000);
			window.setBlurAvatars = function(on) {
				on = !!on;
				if (document.documentElement && document.documentElement.classList) {
					if (on) document.documentElement.classList.add('blur-avatars');
					else document.documentElement.classList.remove('blur-avatars');
				}
				if (window.setBlurAvatarsNative) {
					Promise.resolve(window.setBlurAvatarsNative(on)).catch(function() {});
				}
				return on;
			};
			if (window.getBlurAvatarsNative) {
				window.getBlurAvatarsNative().then(function(on) {
					if (on && document.documentElement && document.documentElement.classList) {
						document.documentElement.classList.add('blur-avatars');
					}
				}).catch(function() {});
			}

			// Auto-lock on idle: the Control Center copy promises "blur chats and
			// media when cursor is idle", so honor it. When enabled, the app
			// blurs after a period of no mouse/keyboard activity, or immediately
			// when the window loses focus, and unblurs on the next interaction.
			// Persisted in localStorage so it survives reloads.
			var AUTO_LOCK_KEY = 'wa_desk_privacy_autolock';
			var autoLockEnabled = storageGet(AUTO_LOCK_KEY) === '1';
			var IDLE_MS = 60000;
			var idleTimer = null;
			var autoLocked = false;

			function isAutoLockEnabled() { return autoLockEnabled; }
			function setAutoLockEnabled(on) {
				autoLockEnabled = !!on;
				storageSet(AUTO_LOCK_KEY, autoLockEnabled ? '1' : '0');
				if (!autoLockEnabled && autoLocked) unlockFromIdle();
				else resetIdleTimer();
				return autoLockEnabled;
			}
			window.isAutoLockEnabled = isAutoLockEnabled;
			window.setAutoLockEnabled = setAutoLockEnabled;
			window.isPrivacyAutoLock = isAutoLockEnabled;
			window.setPrivacyAutoLock = setAutoLockEnabled;

			function lockForIdle() {
				if (!autoLockEnabled || autoLocked) return;
				autoLocked = true;
				applyPrivacyMode(true, true);
			}
			function unlockFromIdle() {
				if (!autoLocked) return;
				autoLocked = false;
				applyPrivacyMode(false, true);
			}
			// mousemove fires continuously; re-arming the idle timer on every
			// event burns the main thread during cursor travel. A few resets
			// per second are more than enough for an idle timeout of minutes.
			var lastIdleReset = 0;
			function resetIdleTimer(force) {
				var now = Date.now();
				if (!force && now - lastIdleReset < 3000) return;
				lastIdleReset = now;
				if (autoLocked) unlockFromIdle();
				clearTimeout(idleTimer);
				if (autoLockEnabled) idleTimer = setTimeout(lockForIdle, IDLE_MS);
			}

			var activityEvents = ['mousemove', 'mousedown', 'keydown', 'scroll', 'touchstart', 'wheel'];
			activityEvents.forEach(function(ev) {
				window.addEventListener(ev, resetIdleTimer, { passive: true, capture: true });
			});
			// Losing window focus is the strongest "stepping away" signal.
			window.addEventListener('blur', function() { if (autoLockEnabled) lockForIdle(); });
			window.addEventListener('focus', function() { resetIdleTimer(true); });
			document.addEventListener('visibilitychange', function() {
				if (document.hidden) { if (autoLockEnabled) lockForIdle(); }
				else {
					resetIdleTimer(true);
					// A refresh dropped while the window was hidden must not wait for
					// the next interval tick to put the markers back.
					if (isPrivacyActive) schedulePrivacySidebarRefresh();
				}
			});
			resetIdleTimer(true);

			window.addEventListener('keydown', function(e) {
				if ((e.metaKey || e.ctrlKey) && e.shiftKey && (e.key === 'p' || e.key === 'P')) {
					e.preventDefault();
					e.stopPropagation();
					window.togglePrivacyMode();
				}
			}, true);
		});

		// Always on Top Toggle (Cmd/Ctrl + Shift + T)
		waRunModule('always-on-top', function() {
			var isPinnedState = false;
			window.toggleAlwaysOnTop = function() {
				if (window.toggleAlwaysOnTopNative) {
					return window.toggleAlwaysOnTopNative().then(function(isPinned) {
						isPinnedState = isPinned;
						showFloatingToast(isPinned ? '📌 Always on Top: Enabled' : '📌 Always on Top: Disabled');
						return isPinned;
					});
				}
				return Promise.resolve(false);
			};
			window.isAlwaysOnTopActive = function() {
				return isPinnedState;
			};

			window.addEventListener('keydown', function(e) {
				if ((e.metaKey || e.ctrlKey) && e.shiftKey && (e.key === 't' || e.key === 'T')) {
					e.preventDefault();
					e.stopPropagation();
					window.toggleAlwaysOnTop();
				}
			}, true);
		});

		// Reload and Refresh Functions (Cmd/Ctrl + R, Cmd/Ctrl + Shift + R, F5)
		window.reloadWhatsApp = function() {
			showFloatingToast('🔄 Reloading conversation...');
			setTimeout(function() { window.location.reload(); }, 200);
		};
		window.hardRefreshWhatsApp = function() {
			showFloatingToast('⚡ Hard refresh (clearing cache)...');
			try {
				if (window.caches && caches.keys) {
					caches.keys().then(function(names) {
						names.forEach(function(name) { caches.delete(name); });
					});
				}
			} catch (e) {}
			setTimeout(function() {
				window.location.href = window.location.origin + window.location.pathname + '?_t=' + Date.now();
			}, 200);
		};

		window.addEventListener('keydown', function(e) {
			if (e.key === 'F5' || ((e.metaKey || e.ctrlKey) && (e.key === 'r' || e.key === 'R') && !e.shiftKey && !e.altKey)) {
				e.preventDefault();
				e.stopPropagation();
				window.reloadWhatsApp();
			} else if ((e.metaKey || e.ctrlKey) && e.shiftKey && (e.key === 'r' || e.key === 'R')) {
				e.preventDefault();
				e.stopPropagation();
				window.hardRefreshWhatsApp();
			}
		}, true);

		// Audio Mute Toggle (Cmd/Ctrl + Shift + M)
		waRunModule('audio-mute', function() {
			var isMuted = false;
			window.toggleMuteAudio = function() {
				isMuted = !isMuted;
				document.querySelectorAll('audio, video').forEach(function(el) {
					el.muted = isMuted;
				});
				showFloatingToast(isMuted ? '🔇 Notification Audio: Muted' : '🔊 Notification Audio: Unmuted');
				return isMuted;
			};
			window.isAudioMuted = function() {
				return isMuted;
			};

			window.addEventListener('keydown', function(e) {
				if ((e.metaKey || e.ctrlKey) && e.shiftKey && (e.key === 'm' || e.key === 'M')) {
					e.preventDefault();
					e.stopPropagation();
					window.toggleMuteAudio();
				}
			}, true);
			document.addEventListener('play', function(e) {
				if (isMuted && e.target && (e.target.tagName === 'AUDIO' || e.target.tagName === 'VIDEO')) {
					e.target.muted = true;
				}
			}, true);
		});

		// Capture diagnostics (issue #57: "the other person can't hear our voice
		// clearly, it's broken like a robot").
		//
		// The app never intercepted capture, so that report had no evidence to
		// work from - only a guess about Chrome-shaped WebRTC paths running on
		// WebKit. This records what the page asks for and what the engine
		// actually grants, so the next report can be answered with numbers.
		//
		// Deliberately a pass-through. The original function is called with the
		// caller's own receiver and arguments, and its return value is handed
		// back untouched. Forcing mono or switching audio processing off here
		// would be an unverified change to every call, and a wrong guess makes
		// calls worse, not better.
		waRunModule('capture-diagnostics', function() {
			// navigator.mediaDevices is not guaranteed to exist at
			// document-creation time, which is exactly when this script is
			// injected. The first version read it once and returned silently when
			// it was missing, so the probe was NEVER installed: the mic: lines
			// issue #57 asks for had never been written by any build, and every
			// request for them came back empty. Retry until the API appears
			// instead of giving up on the first look.
			function installCaptureProbe() {
			var md = navigator.mediaDevices;
			if (!md || typeof md.getUserMedia !== 'function') return false;
			if (md.__waCaptureProbe) return true;
			var original = md.getUserMedia;

			function describeConstraints(c) {
				try {
					if (c === undefined || c === null) return 'none';
					if (typeof c !== 'object') return String(c);
					var parts = [];
					['audio', 'video'].forEach(function(k) {
						var v = c[k];
						if (v === undefined) return;
						if (v === true || v === false || typeof v === 'string') {
							parts.push(k + '=' + String(v));
							return;
						}
						if (typeof v !== 'object') { parts.push(k + '=?'); return; }
						var inner = [];
						Object.keys(v).forEach(function(f) {
							inner.push(f + ':' + String(v[f]));
						});
						parts.push(k + '={' + inner.join(',') + '}');
					});
					return parts.join(' ') || 'empty';
				} catch (e) {
					return 'unreadable';
				}
			}
			function describeStream(stream) {
				try {
					if (!stream || typeof stream.getAudioTracks !== 'function') return 'no stream';
					var tracks = stream.getAudioTracks();
					if (!tracks.length) return 'no audio track';
					var out = [];
					for (var i = 0; i < tracks.length; i++) {
						var s = {};
						try { s = (tracks[i].getSettings && tracks[i].getSettings()) || {}; } catch (e) {}
						out.push('ch=' + s.channelCount + ' rate=' + s.sampleRate +
							' ec=' + s.echoCancellation + ' ns=' + s.noiseSuppression +
							' agc=' + s.autoGainControl +
							' device=' + String(tracks[i].label || '?').slice(0, 60));
					}
					return out.join(' | ');
				} catch (e) {
					return 'unreadable';
				}
			}

			md.getUserMedia = function() {
				var args = arguments;
				try { waDiag('mic', 'getUserMedia constraints: ' + describeConstraints(args[0])); } catch (e) {}
				var result = original.apply(md, args);
				try {
					if (result && typeof result.then === 'function') {
						result.then(function(stream) {
							try { waDiag('mic', 'granted: ' + describeStream(stream)); } catch (e) {}
						}, function(err) {
							try { waDiag('mic', 'rejected: ' + String((err && err.name) || err)); } catch (e) {}
						});
					}
				} catch (e) {}
				return result;
			};
			md.__waCaptureProbe = true;
			waDiag('mic', 'capture probe installed');
			return true;
			}
			if (installCaptureProbe()) return;
			// Bounded retry: 40 x 250 ms is ten seconds, far longer than the
			// gap between document creation and mediaDevices being exposed, and
			// it stops on its own so it can never become a permanent timer.
			var captureProbeAttempts = 0;
			var captureProbeTimer = setInterval(function() {
				captureProbeAttempts++;
				if (installCaptureProbe() || captureProbeAttempts > 40) clearInterval(captureProbeTimer);
			}, 250);
			document.addEventListener('DOMContentLoaded', installCaptureProbe);
			window.addEventListener('load', installCaptureProbe);
		});

		// Auto-Start at Login Toggle (Cmd/Ctrl + Shift + S)
		waRunModule('launch-on-boot', function() {
			var isAutoStartState = false;
			function refreshAutoStartState() {
				if (window.getAutoStartNative) {
					return Promise.resolve(window.getAutoStartNative()).then(function(val) {
						isAutoStartState = !!val;
						return isAutoStartState;
					}).catch(function() { return isAutoStartState; });
				}
				return Promise.resolve(isAutoStartState);
			}
			window.refreshAutoStartState = refreshAutoStartState;
			refreshAutoStartState();

			window.toggleAutoStart = function() {
				if (window.toggleAutoStartNative) {
					return window.toggleAutoStartNative().then(function(isEnabled) {
						isAutoStartState = isEnabled;
						showFloatingToast(isEnabled ? '🚀 Launch on Boot: Enabled' : '🚀 Launch on Boot: Disabled');
						return isEnabled;
					});
				}
				return Promise.resolve(false);
			};
			window.isAutoStartActive = function() {
				return isAutoStartState;
			};

			window.addEventListener('keydown', function(e) {
				if ((e.metaKey || e.ctrlKey) && e.shiftKey && (e.key === 's' || e.key === 'S')) {
					e.preventDefault();
					e.stopPropagation();
					window.toggleAutoStart();
				}
			}, true);
		});

		// In-App Auto Updater UI and Handlers
		waRunModule('app-updater', function() {
			window.showUpdateBanner = function(latestVersion, releaseTitle, downloadUrl) {
				if (document.getElementById('wa-update-banner')) return;
				try {
					if (sessionStorage.getItem('dismissed_update_' + latestVersion) === 'true') return;
				} catch (e) {}

				if (!document.getElementById('wa-update-anim')) {
					var animStyle = document.createElement('style');
					animStyle.id = 'wa-update-anim';
					animStyle.textContent = '@keyframes waSlideDown { from { transform: translateY(-100%); opacity: 0; } to { transform: translateY(0); opacity: 1; } }' +
						'html.wa-update-visible #app { height: calc(100% - var(--wa-update-banner-height, 0px)) !important; margin-top: var(--wa-update-banner-height, 0px) !important; }' +
						'#wa-btn-update:hover { background: #029070 !important; transform: translateY(-1px); }' +
						'#wa-btn-dismiss:hover { color: #e9edef !important; }';
					document.head.appendChild(animStyle);
				}

				var banner = document.createElement('div');
				banner.id = 'wa-update-banner';
				banner.style.cssText = 'position:fixed;top:0;left:0;right:0;box-sizing:border-box;min-height:50px;background:rgba(17,27,33,0.97);backdrop-filter:blur(14px);-webkit-backdrop-filter:blur(14px);border-bottom:1px solid rgba(0,168,132,0.35);padding:9px 18px;display:flex;align-items:center;justify-content:space-between;gap:12px;z-index:9999998;box-shadow:0 6px 24px rgba(0,0,0,0.6);font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,Helvetica,Arial,sans-serif;color:#e9edef;font-size:13px;animation:waSlideDown 0.25s cubic-bezier(0.16,1,0.3,1);';

				var leftWrap = document.createElement('div');
				leftWrap.style.cssText = 'display:flex;align-items:center;gap:10px;min-width:0;flex:1;';

				var badge = document.createElement('span');
				badge.style.cssText = 'background:rgba(0,168,132,0.15);color:#00a884;border:1px solid rgba(0,168,132,0.35);padding:2px 8px;border-radius:12px;font-size:11px;font-weight:600;letter-spacing:0.3px;flex-shrink:0;';
				badge.textContent = 'v' + latestVersion;

				var msg = document.createElement('span');
				msg.id = 'wa-update-text';
				msg.style.cssText = 'white-space:nowrap;overflow:hidden;text-overflow:ellipsis;font-size:12.5px;color:#d1d7db;';
				var titleText = releaseTitle ? releaseTitle : ('WhatsApp Desk v' + latestVersion);
				msg.innerHTML = 'Update available: <strong style="color:#e9edef;">' + escapeHtml(titleText) + '</strong>';

				leftWrap.appendChild(badge);
				leftWrap.appendChild(msg);

				var rightWrap = document.createElement('div');
				rightWrap.style.cssText = 'display:flex;align-items:center;gap:8px;flex-shrink:0;';

				var actionsDiv = document.createElement('div');
				actionsDiv.id = 'wa-update-actions';
				actionsDiv.style.cssText = 'display:flex;align-items:center;gap:8px;';

				var btnUpdate = document.createElement('button');
				btnUpdate.id = 'wa-btn-update';
				btnUpdate.textContent = 'Update Now';
				btnUpdate.style.cssText = 'background:#00a884;color:#111b21;border:none;padding:5px 14px;border-radius:14px;font-size:12px;font-weight:600;cursor:pointer;outline:none;transition:all 0.15s ease;box-shadow:0 2px 8px rgba(0,168,132,0.3);';

				var btnDismiss = document.createElement('button');
				btnDismiss.id = 'wa-btn-dismiss';
				btnDismiss.textContent = 'Later';
				btnDismiss.style.cssText = 'background:transparent;color:#8696a0;border:none;padding:5px 10px;border-radius:14px;font-size:12px;cursor:pointer;outline:none;transition:color 0.15s ease;';

				actionsDiv.appendChild(btnUpdate);
				actionsDiv.appendChild(btnDismiss);

				var progressWrap = document.createElement('div');
				progressWrap.id = 'wa-update-progress-wrap';
				progressWrap.style.cssText = 'display:none;align-items:center;gap:10px;';

				var barTrack = document.createElement('div');
				barTrack.style.cssText = 'width:130px;height:6px;background:rgba(255,255,255,0.12);border-radius:3px;overflow:hidden;';

				var barFill = document.createElement('div');
				barFill.id = 'wa-update-progress-bar';
				barFill.style.cssText = 'width:0%;height:100%;background:#00a884;border-radius:3px;transition:width 0.18s ease;';
				barTrack.appendChild(barFill);

				var pctLabel = document.createElement('span');
				pctLabel.id = 'wa-update-progress-pct';
				pctLabel.style.cssText = 'font-size:11.5px;color:#00a884;font-weight:600;min-width:32px;text-align:right;';
				pctLabel.textContent = '0%';

				progressWrap.appendChild(barTrack);
				progressWrap.appendChild(pctLabel);

				rightWrap.appendChild(actionsDiv);
				rightWrap.appendChild(progressWrap);

				banner.appendChild(leftWrap);
				banner.appendChild(rightWrap);
				var bannerResizeObserver = null;
				var bannerParent = document.body || document.documentElement;
				if (bannerParent) {
					bannerParent.appendChild(banner);
					var layoutRoot = document.documentElement;
					var syncBannerLayout = function() {
						if (!banner.isConnected || !layoutRoot) return;
						layoutRoot.style.setProperty('--wa-update-banner-height', banner.offsetHeight + 'px');
						layoutRoot.classList.add('wa-update-visible');
					};
					syncBannerLayout();
					if (window.ResizeObserver) {
						bannerResizeObserver = new ResizeObserver(syncBannerLayout);
						bannerResizeObserver.observe(banner);
					}
				}

				try {
					if ((!window.isNotificationsEnabled || window.isNotificationsEnabled()) && window.sendNativeNotification) {
						var notifTitle = 'Update Available';
						var notifBody = 'WhatsApp Desk v' + latestVersion + ' is available. Click to update the application.';
						window.sendNativeNotification(notifTitle, notifBody);
					}
				} catch (e) {}

				btnUpdate.onclick = function() {
					if (!downloadUrl && window.triggerCheckForUpdate) {
						window.triggerCheckForUpdate();
						return;
					}
					actionsDiv.style.display = 'none';
					progressWrap.style.display = 'flex';
					btnUpdate.textContent = 'Updating...';
					msg.style.color = '#d1d7db';
					msg.textContent = 'Downloading update package...';
					if (window.startUpdateNative) {
						window.startUpdateNative(downloadUrl);
					}
				};

				btnDismiss.onclick = function() {
					sessionStorage.setItem('dismissed_update_' + latestVersion, 'true');
					if (bannerResizeObserver) {
						bannerResizeObserver.disconnect();
						bannerResizeObserver = null;
					}
					if (banner.parentNode) {
						banner.parentNode.removeChild(banner);
					}
					document.documentElement.classList.remove('wa-update-visible');
					document.documentElement.style.removeProperty('--wa-update-banner-height');
				};
			};

			window.onUpdateProgress = function(pct) {
				var bar = document.getElementById('wa-update-progress-bar');
				var label = document.getElementById('wa-update-progress-pct');
				var msg = document.getElementById('wa-update-text');
				if (bar) bar.style.width = pct + '%';
				if (label) label.textContent = pct + '%';
				if (msg) msg.textContent = 'Downloading update package... ' + pct + '%';
			};

			window.onUpdateStatus = function(statusMsg) {
				var msg = document.getElementById('wa-update-text');
				if (msg) msg.textContent = statusMsg;
			};

			window.onUpdateError = function(errMsg) {
				var actions = document.getElementById('wa-update-actions');
				var prog = document.getElementById('wa-update-progress-wrap');
				var msg = document.getElementById('wa-update-text');
				var retry = document.getElementById('wa-btn-update');
				if (actions) actions.style.display = 'flex';
				if (prog) prog.style.display = 'none';
				if (retry) retry.textContent = 'Retry';
				if (msg) {
					msg.textContent = 'Update failed: ' + (errMsg || 'Unknown error');
					msg.style.color = '#ff8a80';
				}
				showFloatingToast('❌ Failed to update: ' + errMsg);
			};

			// Manual Check Function and Shortcut (Cmd/Ctrl + Shift + U)
			window.triggerCheckForUpdate = function() {
				showFloatingToast('🔍 Checking for updates...');
				if (window.checkForUpdateNative) {
					return window.checkForUpdateNative(true).then(function(res) {
						if (res && res.available) {
							window.showUpdateBanner(res.latest_version, res.release_title, res.download_url);
						} else if (res && res.no_asset_for_platform) {
							showFloatingToast('⬆️ v' + res.latest_version + ' is out, but no build is published for your platform yet.');
						} else if (res && res.check_error) {
							showFloatingToast('⚠️ Update check failed: ' + res.check_error);
						} else {
							var cur = (res && res.current_version) ? res.current_version : '__WA_APP_VERSION__';
							showFloatingToast('✅ WhatsApp Desk is up to date (v' + cur + ')');
						}
						return res;
					}).catch(function() {
						showFloatingToast('⚠️ Unable to check for updates at this time.');
					});
				}
				return Promise.resolve(null);
			};

			window.addEventListener('keydown', function(e) {
				if ((e.metaKey || e.ctrlKey) && e.shiftKey && (e.key === 'u' || e.key === 'U')) {
					e.preventDefault();
					e.stopPropagation();
					window.triggerCheckForUpdate();
				}
			}, true);
		});

		// Native account dock. Docked flush against the far-left edge and pushes
		// WhatsApp's own content over (rather than floating on top of it), so it
		// can never cover WhatsApp's own navigation icons.
		waRunModule('account-dock', function() {
			var dockId = 'wa-account-dock';
			var modalId = 'wa-account-modal';
			var dockClass = 'wa-desk-has-account-dock';
			var switchingId = null;
			var refreshSequence = 0;
			var bridgeRetryCount = 0;
			var maxBridgeRetries = 20;
			var maxAccountsUI = 2;
			// Bottom-zone tool buttons, rebuilt by renderDock(). Each entry keeps
			// { el, isActive } so the theme observer can recolor them without a
			// full dock rebuild (theme flips and privacy/blur toggles land here).
			var toolButtons = [];

			function hasBridge(name) {
				return typeof window[name] === 'function';
			}

			function callBridge(name, args) {
				if (!hasBridge(name)) return Promise.reject(new Error(name + ' is unavailable'));
				try {
					// Native account bridges report refusals as { error: "..." }
					// rather than throwing, so a resolved value is not a success
					// by itself. Treating it as one made "Add"/"Rename" refusals
					// (cap reached, bad label) silently do nothing.
					return Promise.resolve(window[name].apply(window, args || [])).then(function(value) {
						if (value && typeof value === 'object' && !Array.isArray(value) && value.error) {
							var refusal = new Error(String(value.error));
							refusal.fromNative = true;
							throw refusal;
						}
						return value;
					});
				} catch (err) {
					return Promise.reject(err);
				}
			}

			function toastBridgeError(fallback, err) {
				if (!window.showFloatingToast) return;
				var message = err && err.fromNative && err.message ? err.message : fallback;
				window.showFloatingToast(message);
			}

			function isDarkMode() {
				return document.documentElement.classList.contains('dark') || (document.body && document.body.classList.contains('dark'));
			}

			function accountLabel(account, index) {
				var label = account && (account.label || account.name || account.displayName || account.phoneNumber);
				return String(label || ('Account ' + (index + 1))).trim();
			}

			function accountInitials(label) {
				var words = String(label || '').trim().split(/\s+/).filter(Boolean);
				if (!words.length) return '?';
				if (words.length === 1) return words[0].slice(0, 2).toUpperCase();
				return (words[0][0] + words[words.length - 1][0]).toUpperCase();
			}

			function normalizeAccounts(value) {
				var source = Array.isArray(value) ? value : (value && Array.isArray(value.accounts) ? value.accounts : []);
				return source.slice(0, maxAccountsUI).map(function(account, index) {
					account = account || {};
					return {
						id: account.id != null ? account.id : (account.accountId != null ? account.accountId : String(index)),
						label: accountLabel(account, index),
						active: !!(account.active || account.isActive || account.current),
						unread: String(account.lastUnread || account.last_unread || '')
					};
				});
			}

			function ensureDockStyle() {
				if (document.getElementById('wa-account-dock-style')) return;
				var style = document.createElement('style');
				style.id = 'wa-account-dock-style';
				style.textContent =
					'html.' + dockClass + ' #app { margin-left: 64px !important; width: calc(100% - 64px) !important; }' +
				'#' + dockId + ' { position: fixed; top: 0; left: 0; bottom: 0; width: 64px; z-index: 2147483000; display: flex; flex-direction: column; align-items: center; padding: 40px 0 16px; box-sizing: border-box; font-family: -apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif; }' +
				'#' + dockId + ' .wa-dock-scroll { display: flex; flex-direction: column; align-items: center; gap: 10px; overflow-y: auto; flex: 1 1 auto; min-height: 0; padding: 2px; }' +
				'#' + dockId + ' button { flex: none; }' +
				'#' + dockId + ' .wa-dock-divider { width: 30px; height: 1px; flex: none; }' +
				'#' + dockId + ' .wa-dock-tools { display: flex; flex-direction: column; align-items: center; gap: 8px; flex: none; padding-top: 2px; }' +
				'#' + dockId + ' .wa-dock-tool { display: flex; align-items: center; justify-content: center; width: 32px; height: 32px; padding: 0; border-radius: 9px; border: 1px solid transparent; background: transparent; cursor: pointer; outline: none; transition: background-color .15s ease, color .15s ease; }' +
					'#' + dockId + ' button:focus-visible { outline: 2px solid #00a884; outline-offset: 2px; }';
				(document.head || document.documentElement).appendChild(style);
			}

			function removeDock() {
				var existing = document.getElementById(dockId);
				if (existing && existing.parentNode) existing.parentNode.removeChild(existing);
				document.documentElement.classList.remove(dockClass);
			}

			function showBridgeUnavailable() {
				if (window.showFloatingToast) window.showFloatingToast('Account controls are unavailable.');
			}

			function closeAccountModal() {
				var overlay = document.getElementById(modalId);
				if (overlay && overlay.parentNode) overlay.parentNode.removeChild(overlay);
			}

			// Replaces window.prompt(), which WKWebView (and WebView2/WebKitGTK) never
			// actually shows unless the native shell wires up a UI-delegate panel for
			// it. Without that, prompt() silently returns null, which made Add/Rename
			// look like a dead click. This modal is pure DOM, so it behaves the same
			// on every platform with no native dialog support required.
			function showAccountLabelModal(options) {
				return new Promise(function(resolve) {
					closeAccountModal();
					var dark = isDarkMode();
					var surface = dark ? '#233138' : '#ffffff';
					var text = dark ? '#e9edef' : '#111b21';
					var muted = dark ? '#8696a0' : '#667781';
					var border = dark ? '#3b4a54' : '#d1d7db';
					var inputBg = dark ? '#2a3942' : '#f0f2f5';

					var overlay = document.createElement('div');
					overlay.id = modalId;
					overlay.style.cssText = 'position:fixed;inset:0;background:rgba(11,20,26,.55);z-index:2147483001;display:flex;align-items:center;justify-content:center;padding:20px;box-sizing:border-box;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;opacity:0;transition:opacity 140ms ease;';

					var panel = document.createElement('form');
					panel.setAttribute('role', 'dialog');
					panel.setAttribute('aria-modal', 'true');
					panel.setAttribute('aria-labelledby', modalId + '-title');
					panel.style.cssText = 'width:320px;max-width:100%;background:' + surface + ';color:' + text + ';border-radius:12px;box-shadow:0 20px 50px rgba(0,0,0,.35);padding:20px;box-sizing:border-box;';

					var title = document.createElement('h2');
					title.id = modalId + '-title';
					title.textContent = options.title;
					title.style.cssText = 'margin:0 0 12px;font-size:16px;font-weight:600;letter-spacing:-.1px;';
					panel.appendChild(title);

					var input = document.createElement('input');
					input.type = 'text';
					input.value = options.initialValue || '';
					input.maxLength = 32;
					input.placeholder = 'e.g. Personal, Work';
					input.style.cssText = 'width:100%;box-sizing:border-box;background:' + inputBg + ';color:' + text + ';border:1px solid ' + border + ';border-radius:8px;padding:9px 11px;font-size:13px;outline:none;';
					panel.appendChild(input);

					var hint = document.createElement('p');
					hint.textContent = 'Up to 32 characters. Shown only on this device.';
					hint.style.cssText = 'margin:8px 0 0;font-size:11px;line-height:1.5;color:' + muted + ';';
					panel.appendChild(hint);

					var actions = document.createElement('div');
					actions.style.cssText = 'display:flex;justify-content:flex-end;gap:8px;margin-top:18px;';

					var cancel = document.createElement('button');
					cancel.type = 'button';
					cancel.textContent = 'Cancel';
					cancel.style.cssText = 'background:transparent;border:0;color:' + muted + ';font-size:13px;padding:8px 12px;cursor:pointer;border-radius:6px;';

					var confirmBtn = document.createElement('button');
					confirmBtn.type = 'submit';
					confirmBtn.textContent = options.confirmText || 'Save';
					confirmBtn.style.cssText = 'background:#00a884;border:0;color:#f7f9fa;font-size:13px;font-weight:600;padding:8px 14px;cursor:pointer;border-radius:6px;';

					actions.appendChild(cancel);
					actions.appendChild(confirmBtn);
					panel.appendChild(actions);

					function finish(value) {
						overlay.style.opacity = '0';
						setTimeout(function() {
							closeAccountModal();
							resolve(value);
						}, 120);
					}

					panel.addEventListener('submit', function(e) {
						e.preventDefault();
						var value = input.value.trim();
						if (!value) { input.focus(); return; }
						finish(value);
					});
					cancel.onclick = function() { finish(null); };
					overlay.addEventListener('keydown', function(e) {
						if (e.key === 'Escape') { e.stopPropagation(); finish(null); }
					});
					overlay.addEventListener('mousedown', function(e) {
						if (e.target === overlay) finish(null);
					});

					overlay.appendChild(panel);
					document.body.appendChild(overlay);
					requestAnimationFrame(function() {
						overlay.style.opacity = '1';
						input.focus();
						input.select();
					});
				});
			}

			function showSwitchVeil() {
				// A gentle full-window veil on the outgoing page. While the native
				// swap parks this page on top for a beat, the veil reads as an
				// intentional transition instead of a frozen page. Pure CSS, no
				// backdrop-filter (that would force expensive offscreen compositing
				// while two webviews are briefly alive). No timers; it dies with
				// this page when the new engine takes over.
				var existing = document.getElementById('wa-switch-veil');
				if (existing) return;
				var veil = document.createElement('div');
				veil.id = 'wa-switch-veil';
				veil.setAttribute('aria-hidden', 'true');
				veil.style.cssText = 'position:fixed;inset:0;z-index:2147483600;background:rgba(11,20,26,.5);opacity:0;transition:opacity 180ms ease;pointer-events:none;';
				(document.body || document.documentElement).appendChild(veil);
				requestAnimationFrame(function() { veil.style.opacity = '1'; });
			}

			function hideSwitchVeil() {
				var veil = document.getElementById('wa-switch-veil');
				if (veil && veil.parentNode) veil.parentNode.removeChild(veil);
			}

			function requestSwitch(account) {
				// The active chip is not a switch target. Clicking it used to raise
				// the switch veil, the native side then (correctly) refused the
				// no-op switch, and nothing ever took the veil down again: the
				// whole window stayed dimmed until a reload.
				if (account && account.active) return;
				if (switchingId !== null || !hasBridge('requestAccountSwitchNative')) {
					if (!hasBridge('requestAccountSwitchNative')) showBridgeUnavailable();
					return;
				}
				closeAccountMenu();
				switchingId = account.id;
				renderDock(window.__waAccountRailAccounts || []);
				showSwitchVeil();
				// Freeze background work on the outgoing page while it is parked:
				// two WhatsApp pages briefly alive would otherwise double the
				// renderer load right when the fresh account starts painting.
				waBackgroundWorkBusyUntil = Date.now() + 5000;
				callBridge('requestAccountSwitchNative', [account.id, String(window.__waDockLastBadge || '')]).then(function(accepted) {
					// false = the native side declined (a swap still settling, or the
					// target already active). This page stays, so the veil must go.
					if (accepted === false) {
						hideSwitchVeil();
						waBackgroundWorkBusyUntil = 0;
					}
					// Native switching may terminate and relaunch the whole process. If it
					// does not, refresh the active marker before unlocking the dock.
					return loadAccounts();
				}).catch(function() {
					hideSwitchVeil();
					waBackgroundWorkBusyUntil = 0;
					if (window.showFloatingToast) window.showFloatingToast('Unable to switch account.');
				}).then(function() {
					switchingId = null;
					renderDock(window.__waAccountRailAccounts || []);
				});
			}

			function renameAccount(account) {
				if (!hasBridge('renameAccountNative')) {
					showBridgeUnavailable();
					return;
				}
				showAccountLabelModal({ title: 'Rename account', initialValue: account.label, confirmText: 'Rename' }).then(function(label) {
					if (label === null) return;
					return callBridge('renameAccountNative', [account.id, label]).then(loadAccounts).catch(function(err) {
						toastBridgeError('Unable to rename account.', err);
					});
				});
			}

			// Removing is offered only where it is allowed, mirroring
			// removeAccount() in accounts.go: never the first account (it is the
			// original profile) and never the active one (its engine owns the
			// profile). The native side enforces the same rules regardless.
			function canRemoveAccount(account, index) {
				return index > 0 && !account.active;
			}

			function removeAccountFlow(account) {
				if (!hasBridge('removeAccountNative')) {
					showBridgeUnavailable();
					return;
				}
				showAccountConfirmModal({
					title: 'Remove "' + account.label + '"?',
					body: 'This account is removed from WhatsApp Desk and its saved session is set aside on this computer. To use it again you will need to add it and scan the QR code. Also unlink this device on your phone: WhatsApp → Settings → Linked devices.',
					confirmText: 'Remove',
					danger: true
				}).then(function(ok) {
					if (!ok) return;
					return callBridge('removeAccountNative', [account.id]).then(function() {
						if (window.showFloatingToast) window.showFloatingToast('Account "' + account.label + '" removed.');
						return loadAccounts();
					}).catch(function(err) {
						toastBridgeError('Unable to remove account.', err);
					});
				});
			}

			var accountMenuId = 'wa-account-menu';

			// Detaches the open menu's document listeners. They used to remove
			// themselves only when they fired, so a menu closed by choosing an
			// item left both behind: the stale mousedown handler then closed the
			// NEXT menu the moment one of its items was pressed, and a keydown
			// handler piled up for every menu ever opened.
			var accountMenuCleanup = null;

			function closeAccountMenu() {
				if (accountMenuCleanup) {
					accountMenuCleanup();
					accountMenuCleanup = null;
				}
				var menu = document.getElementById(accountMenuId);
				if (menu && menu.parentNode) menu.parentNode.removeChild(menu);
			}

			// Right-click menu on an account chip. Before this, rename was only
			// reachable by an undiscoverable double-click and an account could not
			// be removed at all.
			function showAccountMenu(account, index, x, y) {
				closeAccountMenu();
				var dark = isDarkMode();
				var menu = document.createElement('div');
				menu.id = accountMenuId;
				menu.setAttribute('role', 'menu');
				menu.style.cssText = 'position:fixed;left:' + Math.max(4, x) + 'px;top:' + Math.max(4, y) + 'px;z-index:2147483002;min-width:180px;padding:6px 0;border-radius:8px;background:' + (dark ? '#233138' : '#ffffff') + ';color:' + (dark ? '#e9edef' : '#111b21') + ';box-shadow:0 8px 28px rgba(0,0,0,.28);font:13px -apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;';
				function item(label, enabled, hint, action) {
					var row = document.createElement('button');
					row.type = 'button';
					row.setAttribute('role', 'menuitem');
					row.textContent = label;
					row.disabled = !enabled;
					if (hint) row.title = hint;
					row.style.cssText = 'display:block;width:100%;text-align:left;background:transparent;border:0;padding:8px 14px;font:inherit;color:inherit;cursor:' + (enabled ? 'pointer' : 'default') + ';opacity:' + (enabled ? '1' : '.45') + ';';
					row.onmouseenter = function() { if (enabled) row.style.background = dark ? 'rgba(134,150,160,.15)' : 'rgba(17,27,33,.06)'; };
					row.onmouseleave = function() { row.style.background = 'transparent'; };
					row.onclick = function() { closeAccountMenu(); if (enabled) action(); };
					menu.appendChild(row);
				}
				if (!account.active) item('Switch to this account', switchingId === null, '', function() { requestSwitch(account); });
				item('Rename…', true, '', function() { renameAccount(account); });
				var removable = canRemoveAccount(account, index);
				item('Remove account…', removable,
					removable ? '' : (index === 0 ? 'The first account cannot be removed.' : 'Switch to the other account first.'),
					function() { removeAccountFlow(account); });
				document.documentElement.appendChild(menu);
				// Keep the menu on screen near the window's bottom edge.
				var rect = menu.getBoundingClientRect();
				if (rect.bottom > window.innerHeight - 4) menu.style.top = Math.max(4, window.innerHeight - rect.height - 4) + 'px';
				var onDown = function(e) { if (!menu.contains(e.target)) closeAccountMenu(); };
				var onKey = function(e) { if (e.key === 'Escape') closeAccountMenu(); };
				// Armed on the next turn so the right-click that opened the menu
				// does not immediately close it.
				var armTimer = setTimeout(function() {
					document.addEventListener('mousedown', onDown, true);
					document.addEventListener('keydown', onKey, true);
				}, 0);
				accountMenuCleanup = function() {
					clearTimeout(armTimer);
					document.removeEventListener('mousedown', onDown, true);
					document.removeEventListener('keydown', onKey, true);
				};
			}

			function showAccountConfirmModal(options) {
				return new Promise(function(resolve) {
					closeAccountModal();
					var dark = isDarkMode();
					var overlay = document.createElement('div');
					overlay.id = modalId;
					overlay.style.cssText = 'position:fixed;inset:0;background:rgba(11,20,26,.55);z-index:2147483001;display:flex;align-items:center;justify-content:center;padding:20px;box-sizing:border-box;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;';
					var panel = document.createElement('div');
					panel.setAttribute('role', 'alertdialog');
					panel.setAttribute('aria-modal', 'true');
					panel.style.cssText = 'width:360px;max-width:100%;background:' + (dark ? '#233138' : '#ffffff') + ';color:' + (dark ? '#e9edef' : '#111b21') + ';border-radius:12px;box-shadow:0 20px 50px rgba(0,0,0,.35);padding:20px;box-sizing:border-box;';
					var title = document.createElement('h2');
					title.textContent = options.title;
					title.style.cssText = 'margin:0 0 10px;font-size:16px;font-weight:600;';
					var body = document.createElement('p');
					body.textContent = options.body;
					body.style.cssText = 'margin:0;font-size:13px;line-height:1.5;color:' + (dark ? '#8696a0' : '#667781') + ';';
					var actions = document.createElement('div');
					actions.style.cssText = 'display:flex;justify-content:flex-end;gap:8px;margin-top:18px;';
					var cancel = document.createElement('button');
					cancel.type = 'button';
					cancel.textContent = 'Cancel';
					cancel.style.cssText = 'background:transparent;border:0;color:' + (dark ? '#8696a0' : '#667781') + ';font-size:13px;padding:8px 12px;cursor:pointer;border-radius:6px;';
					var confirmBtn = document.createElement('button');
					confirmBtn.type = 'button';
					confirmBtn.textContent = options.confirmText || 'OK';
					confirmBtn.style.cssText = 'background:' + (options.danger ? '#ea0038' : '#00a884') + ';border:0;color:#ffffff;font-size:13px;font-weight:600;padding:8px 14px;cursor:pointer;border-radius:6px;';
					function finish(value) { closeAccountModal(); resolve(value); }
					cancel.onclick = function() { finish(false); };
					confirmBtn.onclick = function() { finish(true); };
					overlay.addEventListener('keydown', function(e) { if (e.key === 'Escape') { e.stopPropagation(); finish(false); } });
					overlay.addEventListener('mousedown', function(e) { if (e.target === overlay) finish(false); });
					actions.appendChild(cancel);
					actions.appendChild(confirmBtn);
					panel.appendChild(title);
					panel.appendChild(body);
					panel.appendChild(actions);
					overlay.appendChild(panel);
					document.body.appendChild(overlay);
					cancel.focus();
				});
			}

			// Message a number that is not saved as a contact (#89). WhatsApp Web
			// opens such a chat itself from /send?phone=<digits>; this only asks
			// for the number and normalizes it. Returns the digits to use, or an
			// object with a user-facing error.
			function normalizeChatPhoneNumber(raw) {
				var value = String(raw || '').trim();
				if (!value) return { error: 'Enter a phone number.' };
				var international = false;
				if (value.charAt(0) === '+') {
					international = true;
					value = value.slice(1);
				}
				// Spaces, dashes, dots, slashes and brackets are common in pasted
				// numbers; anything else means it is not a phone number.
				if (/[^0-9\s\-().\/]/.test(value)) return { error: 'Use digits only, e.g. +62 812 3456 7890.' };
				var digits = value.replace(/[^0-9]/g, '');
				if (!international && digits.indexOf('00') === 0) {
					international = true;
					digits = digits.slice(2);
				}
				if (digits.charAt(0) === '0') {
					return { error: 'Start with the country code instead of 0, e.g. +62 812 3456 7890.' };
				}
				// E.164 allows at most 15 digits; anything under 8 cannot be a
				// mobile number with its country code.
				if (digits.length < 8 || digits.length > 15) return { error: 'That number is too ' + (digits.length < 8 ? 'short' : 'long') + '. Include the country code.' };
				return { digits: digits };
			}

			function showChatByNumberModal() {
				return new Promise(function(resolve) {
					closeAccountModal();
					var dark = isDarkMode();
					var surface = dark ? '#233138' : '#ffffff';
					var text = dark ? '#e9edef' : '#111b21';
					var muted = dark ? '#8696a0' : '#667781';
					var border = dark ? '#3b4a54' : '#d1d7db';
					var inputBg = dark ? '#2a3942' : '#f0f2f5';

					var overlay = document.createElement('div');
					overlay.id = modalId;
					overlay.style.cssText = 'position:fixed;inset:0;background:rgba(11,20,26,.55);z-index:2147483001;display:flex;align-items:center;justify-content:center;padding:20px;box-sizing:border-box;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;';

					var panel = document.createElement('form');
					panel.setAttribute('role', 'dialog');
					panel.setAttribute('aria-modal', 'true');
					panel.setAttribute('aria-labelledby', modalId + '-title');
					panel.style.cssText = 'width:340px;max-width:100%;background:' + surface + ';color:' + text + ';border-radius:12px;box-shadow:0 20px 50px rgba(0,0,0,.35);padding:20px;box-sizing:border-box;';

					var title = document.createElement('h2');
					title.id = modalId + '-title';
					title.textContent = 'Message a phone number';
					title.style.cssText = 'margin:0 0 12px;font-size:16px;font-weight:600;letter-spacing:-.1px;';
					panel.appendChild(title);

					var input = document.createElement('input');
					input.type = 'tel';
					input.autocomplete = 'off';
					input.spellcheck = false;
					input.maxLength = 32;
					input.placeholder = '+62 812 3456 7890';
					input.setAttribute('aria-describedby', modalId + '-hint');
					input.style.cssText = 'width:100%;box-sizing:border-box;background:' + inputBg + ';color:' + text + ';border:1px solid ' + border + ';border-radius:8px;padding:9px 11px;font-size:14px;outline:none;';
					panel.appendChild(input);

					var hint = document.createElement('p');
					hint.id = modalId + '-hint';
					hint.setAttribute('aria-live', 'polite');
					var defaultHint = 'Include the country code. The number does not need to be in your contacts.';
					hint.textContent = defaultHint;
					hint.style.cssText = 'margin:8px 0 0;font-size:11px;line-height:1.5;color:' + muted + ';';
					panel.appendChild(hint);

					var actions = document.createElement('div');
					actions.style.cssText = 'display:flex;justify-content:flex-end;gap:8px;margin-top:18px;';
					var cancel = document.createElement('button');
					cancel.type = 'button';
					cancel.textContent = 'Cancel';
					cancel.style.cssText = 'background:transparent;border:0;color:' + muted + ';font-size:13px;padding:8px 12px;cursor:pointer;border-radius:6px;';
					var confirmBtn = document.createElement('button');
					confirmBtn.type = 'submit';
					confirmBtn.textContent = 'Open chat';
					confirmBtn.style.cssText = 'background:#00a884;border:0;color:#f7f9fa;font-size:13px;font-weight:600;padding:8px 14px;cursor:pointer;border-radius:6px;';
					actions.appendChild(cancel);
					actions.appendChild(confirmBtn);
					panel.appendChild(actions);

					function finish(value) {
						closeAccountModal();
						resolve(value);
					}
					function showError(message) {
						hint.textContent = message;
						hint.style.color = '#f15c6d';
						input.style.borderColor = '#f15c6d';
						input.focus();
					}
					input.addEventListener('input', function() {
						hint.textContent = defaultHint;
						hint.style.color = muted;
						input.style.borderColor = border;
					});
					panel.addEventListener('submit', function(e) {
						e.preventDefault();
						var result = normalizeChatPhoneNumber(input.value);
						if (result.error) { showError(result.error); return; }
						finish(result.digits);
					});
					cancel.onclick = function() { finish(null); };
					overlay.addEventListener('keydown', function(e) {
						if (e.key === 'Escape') { e.stopPropagation(); finish(null); }
					});
					overlay.addEventListener('mousedown', function(e) {
						if (e.target === overlay) finish(null);
					});

					overlay.appendChild(panel);
					document.body.appendChild(overlay);
					requestAnimationFrame(function() { input.focus(); });
				});
			}

			// WhatsApp Web loads the chat (or its own "not on WhatsApp" notice)
			// from /send. It is a full page load, so it is refused while an
			// account switch is under way.
			function openChatByNumber() {
				if (switchingId !== null) return;
				showChatByNumberModal().then(function(digits) {
					if (!digits) return;
					if (window.showFloatingToast) window.showFloatingToast('Opening chat with +' + digits + '…');
					window.location.href = 'https://web.whatsapp.com/send?phone=' + encodeURIComponent(digits);
				});
			}
			window.openChatByNumber = openChatByNumber;

			function createAccount() {
				if (switchingId !== null) return;
				if (!hasBridge('createAccountNative')) {
					showBridgeUnavailable();
					return;
				}
				var current = window.__waAccountRailAccounts || [];
				if (current.length >= maxAccountsUI) {
					if (window.showFloatingToast) window.showFloatingToast('A maximum of ' + maxAccountsUI + ' accounts is supported.');
					return;
				}
				showAccountLabelModal({ title: 'Add account', confirmText: 'Add' }).then(function(label) {
					if (label === null) return;
					return callBridge('createAccountNative', [label]).then(function() {
						if (window.showFloatingToast) window.showFloatingToast('Account "' + label + '" added. Click it to switch, then scan the QR code.');
						return loadAccounts();
					}).catch(function(err) {
						toastBridgeError('Unable to create account.', err);
					});
				});
			}

			function applyDockTheme(dock) {
				var dark = isDarkMode();
				dock.style.background = dark ? '#111b21' : '#f0f2f5';
				dock.style.borderRight = '1px solid ' + (dark ? 'rgba(134,150,160,.18)' : 'rgba(17,27,33,.10)');
			}

			// ---- Bottom tool zone (support features, kept out of the account area) ----
			// Every entry rides on an existing toggle that is already event-driven;
			// the dock never polls. States are read from the same synchronous getters
			// the shortcuts use, so the icons stay truthful even when a feature was
			// flipped via keyboard (Cmd+Shift+P / T) instead of a click.
			function toolSvg(name) {
				if (name === 'chatnumber') {
					// Speech bubble with a dial pad: "message a number".
					return '<svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 11.5a8.4 8.4 0 0 1-12.4 7.4L3 21l2.1-5.6A8.4 8.4 0 1 1 21 11.5z"/><path d="M9 9h.01M12 9h.01M15 9h.01M9 12h.01M12 12h.01M15 12h.01M12 15h.01"/></svg>';
				}
				if (name === 'privacy') {
					return '<svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7-10-7-10-7z"/><circle cx="12" cy="12" r="3"/></svg>';
				}
				if (name === 'ontop') {
					return '<svg viewBox="0 0 24 24" width="17" height="17" fill="currentColor" aria-hidden="true"><path d="M15 3l6 6-4.5 1.3-2.7 5.4-2.6-2.6L5 19l-1-1 5.9-6.2-2.6-2.6 5.4-2.7L15 3z"/></svg>';
				}
				return '<svg viewBox="0 0 24 24" width="17" height="17" fill="currentColor" aria-hidden="true"><circle cx="12" cy="7.5" r="4"/><path d="M4 20.5c0-4 3.6-6.5 8-6.5s8 2.5 8 6.5V21H4v-.5z"/></svg>';
			}

			function toolDefs() {
				var defs = [];
				if (typeof window.openChatByNumber === 'function') {
					defs.push({
						id: 'chatnumber',
						name: 'Message a phone number',
						hint: '⌘/Ctrl+Shift+O',
						click: function() { window.openChatByNumber(); },
						isActive: function() { return false; }
					});
				}
				if (typeof window.togglePrivacyMode === 'function' && typeof window.isPrivacyModeActive === 'function') {
					defs.push({
						id: 'privacy',
						name: 'Privacy Mode',
						hint: '\u2318/Ctrl+Shift+P',
						click: function() { window.togglePrivacyMode(); },
						isActive: function() { return !!window.isPrivacyModeActive(); }
					});
				}
				if (typeof window.toggleAlwaysOnTop === 'function' && typeof window.isAlwaysOnTopActive === 'function') {
					defs.push({
						id: 'ontop',
						name: 'Always on Top',
						hint: '\u2318/Ctrl+Shift+T',
						// Native state, no DOM class change: recolor from the toggle result.
						click: function() { window.toggleAlwaysOnTop().then(updateToolTheme).catch(function() {}); },
						isActive: function() { return !!window.isAlwaysOnTopActive(); }
					});
				}
				if (typeof window.setBlurAvatars === 'function' && typeof window.isBlurAvatars === 'function') {
					defs.push({
						id: 'blur',
						name: 'Blur Profile Photos',
						hint: '',
						click: function() { window.setBlurAvatars(!window.isBlurAvatars()); },
						isActive: function() { return !!window.isBlurAvatars(); }
					});
				}
				return defs;
			}

			function updateToolTheme() {
				var dark = isDarkMode();
				var muted = dark ? '#8696a0' : '#667781';
				toolButtons.forEach(function(tool) {
					if (!tool.el) return;
					var active = false;
					try { active = tool.isActive(); } catch (err) {}
					tool.el.style.color = active ? '#ffffff' : muted;
					tool.el.style.background = active ? '#00a884' : 'transparent';
					tool.el.style.borderColor = active ? '#00a884' : 'transparent';
				});
				var divider = document.getElementById(dockId + '-divider');
				if (divider) divider.style.background = dark ? 'rgba(134,150,160,.30)' : 'rgba(17,27,33,.14)';
			}

			function renderToolZone(dock) {
				var defs = toolDefs();
				if (!defs.length) {
					toolButtons = [];
					return;
				}
				var divider = document.createElement('div');
				divider.className = 'wa-dock-divider';
				divider.id = dockId + '-divider';
				dock.appendChild(divider);

				var wrap = document.createElement('div');
				wrap.className = 'wa-dock-tools';
				wrap.setAttribute('aria-label', 'Quick tools');
				toolButtons = defs.map(function(def) {
					var btn = document.createElement('button');
					btn.type = 'button';
					btn.className = 'wa-dock-tool';
					btn.title = def.name + (def.hint ? '\n' + def.hint : '');
					btn.setAttribute('aria-label', def.name);
					btn.innerHTML = toolSvg(def.id);
					btn.onclick = function() { def.click(); };
					wrap.appendChild(btn);
					return { el: btn, isActive: def.isActive };
				});
				dock.appendChild(wrap);
			}

			function renderDock(accounts) {
				window.__waAccountRailAccounts = accounts;
				ensureDockStyle();
				document.documentElement.classList.add(dockClass);

				var dock = document.getElementById(dockId);
				if (!dock) {
					dock = document.createElement('nav');
					dock.id = dockId;
					dock.setAttribute('aria-label', 'Accounts');
					document.documentElement.appendChild(dock);
				}
				applyDockTheme(dock);
				dock.innerHTML = '';

				var scroll = document.createElement('div');
				scroll.className = 'wa-dock-scroll';

				accounts.forEach(function(account, index) {
					var isSwitching = switchingId !== null && String(switchingId) === String(account.id);
					var button = document.createElement('button');
					button.type = 'button';
					button.disabled = switchingId !== null;
					button.setAttribute('aria-label', (account.active ? 'Active account: ' : 'Switch to ') + account.label + '. Right-click for options.');
					// Only one account runs at a time (see docs/research), so an
					// inactive account receives no messages or notifications until
					// it is opened. Say so where the user looks, instead of letting
					// a silent account read as a broken one.
					button.title = account.label + (account.active ? ' (active)' : '\nNotifications paused until you switch to it') + '\nRight-click for options';
					button.style.cssText = 'position:relative;width:38px;height:38px;padding:0;border-radius:50%;border:2px solid ' + (account.active ? '#00a884' : 'transparent') + ';background:' + (account.active ? '#005c4b' : '#2a3942') + ';color:#e9edef;font-size:12px;font-weight:700;letter-spacing:.2px;cursor:' + (switchingId !== null ? 'wait' : 'pointer') + ';outline:none;transition:transform .15s ease,background-color .15s ease,border-color .15s ease;';
					button.textContent = isSwitching ? '…' : accountInitials(account.label);
					if (isSwitching) button.setAttribute('aria-busy', 'true');
					// Unread hint: a snapshot recorded when this account was last
					// switched away from. Only shown on inactive chips; the active
					// account's live badge is WhatsApp's own title badge.
					if (!account.active && account.unread && !isSwitching) {
						var dot = document.createElement('span');
						dot.style.cssText = 'position:absolute;top:-4px;right:-4px;min-width:18px;height:18px;padding:0 4px;box-sizing:border-box;border-radius:9px;background:#25d366;color:#111b21;font-size:10px;font-weight:700;line-height:18px;text-align:center;';
						dot.textContent = account.unread;
						button.appendChild(dot);
						button.title = account.label + '\n' + account.unread + ' unread when last active\nNotifications paused until you switch to it\nRight-click for options';
					}
					button.onclick = function() { requestSwitch(account); };
					button.ondblclick = function(e) { e.preventDefault(); renameAccount(account); };
					button.oncontextmenu = function(e) {
						e.preventDefault();
						e.stopPropagation();
						if (switchingId !== null) return;
						showAccountMenu(account, index, e.clientX + 2, e.clientY + 2);
					};
					button.onmouseenter = function() { if (!button.disabled) button.style.transform = 'scale(1.06)'; };
					button.onmouseleave = function() { button.style.transform = 'scale(1)'; };
					scroll.appendChild(button);
				});

				dock.appendChild(scroll);

				// The rail offers the add control only while a slot is free. With
				// the cap at two accounts, a permanently greyed-out control once
				// both chips are on screen reads as a broken button rather than a
				// limit, so it is left out of the dock entirely at the cap.
				// renderDock runs again after every account change, so the control
				// returns the moment a slot frees up.
				if (accounts.length < maxAccountsUI) {
					var add = document.createElement('button');
					add.type = 'button';
					add.disabled = switchingId !== null;
					add.setAttribute('aria-label', 'Add account');
					add.title = 'Add account';
					add.textContent = '+';
					var addColor = isDarkMode() ? '#8696a0' : '#667781';
					add.style.cssText = 'margin-top:10px;width:38px;height:38px;padding:0;border-radius:50%;border:1px dashed ' + addColor + ';background:transparent;color:' + addColor + ';font-size:22px;font-weight:300;line-height:1;cursor:' + (add.disabled ? 'default' : 'pointer') + ';outline:none;flex:none;';
					add.onclick = createAccount;
					dock.appendChild(add);
				}

				// Partitioned dock: accounts (+ add) above, support-feature icons
				// pinned below the divider. The scroll area flexes, so tools stay
				// visible even with both account chips on screen.
				renderToolZone(dock);
				updateToolTheme();
			}

			function loadAccounts() {
				var sequence = ++refreshSequence;
				if (!hasBridge('getAccountsNative')) {
					removeDock();
					return Promise.resolve([]);
				}
				return callBridge('getAccountsNative').then(function(value) {
					var accounts = normalizeAccounts(value);
					if (sequence === refreshSequence) renderDock(accounts);
					return accounts;
				}).catch(function() {
					if (sequence === refreshSequence) removeDock();
					return [];
				});
			}

			function initializeDock() {
				if (!hasBridge('getAccountsNative')) {
					if (bridgeRetryCount++ < maxBridgeRetries) setTimeout(initializeDock, 250);
					return;
				}
				loadAccounts();
			}

			// Cmd/Ctrl+Shift+O: message a phone number that is not a contact.
			window.addEventListener('keydown', function(e) {
				if (!(e.metaKey || e.ctrlKey) || !e.shiftKey || e.altKey || (e.key !== 'o' && e.key !== 'O')) return;
				e.preventDefault();
				openChatByNumber();
			}, true);

			window.addEventListener('keydown', function(e) {
				if (!(e.metaKey || e.ctrlKey) || !e.shiftKey || e.altKey || (e.key !== '1' && e.key !== '2')) return;
				var accounts = window.__waAccountRailAccounts || [];
				var account = accounts[Number(e.key) - 1];
				if (!account) return;
				e.preventDefault();
				requestSwitch(account);
			}, true);

			var dockThemeObserver = new MutationObserver(function() {
				var dock = document.getElementById(dockId);
				if (dock) applyDockTheme(dock);
				// Privacy/blur toggles land as <html> class flips, so this observer
				// is also the cheapest truthful refresh for tool active states.
				updateToolTheme();
			});
			// documentElement is null when the script is injected before the DOM
			// exists (WebView2's AddScriptToExecuteOnDocumentCreated), and observe()
			// rejects a null target. Defer to DOMContentLoaded in that case instead
			// of throwing, so the dock still initializes on pre-DOM injection.
			function observeDockTheme() {
				if (!document.documentElement) return false;
				dockThemeObserver.observe(document.documentElement, { attributes: true, attributeFilter: ['class', 'data-wa-desk-theme'] });
				return true;
			}
			if (!observeDockTheme()) document.addEventListener('DOMContentLoaded', observeDockTheme, { once: true });

			initializeDock();
			document.addEventListener('DOMContentLoaded', initializeDock, { once: true });
		});

		// Dynamic Responsive Desktop Layout (enables seamless shrinking and expanding)
		waRunModule('responsive-css', function() {
			var respStyle = document.createElement('style');
			respStyle.id = 'whatsapp-desktop-responsive';
			respStyle.textContent = '' +
				'html, body, #app { width: 100% !important; height: 100% !important; min-width: 0 !important; overflow: hidden !important; -webkit-font-smoothing: antialiased; }' +
				'#app > div, #app .two { width: 100% !important; height: 100% !important; min-width: 0 !important; max-width: 100% !important; top: 0 !important; margin: 0 !important; border-radius: 0 !important; }' +
				'[data-testid="status-v3"] { min-width: 0 !important; width: 100% !important; height: 100% !important; }' +
				'@media screen and (min-width: 641px) {' +
				'  #pane-side, div[data-testid="chat-list"] { min-width: 200px !important; -webkit-overflow-scrolling: touch !important; }' +
				'  #main { min-width: 240px !important; -webkit-overflow-scrolling: touch !important; }' +
				'}' +
				'@media screen and (max-width: 640px) {' +
				'  #pane-side, div[data-testid="chat-list"], #main { min-width: 0 !important; }' +
				'}';

			// Once <head> exists the style never needs re-injection, so poll only
			// via a cheap head observer instead of an endless 2.5s interval.
			function injectResponsive() {
				var targetHead = document.head || (document.documentElement && document.documentElement.querySelector && document.documentElement.querySelector('head'));
				if (targetHead && !document.getElementById('whatsapp-desktop-responsive')) {
					targetHead.appendChild(respStyle);
					try { observer.disconnect(); } catch (e) {}
				}
			}
			var observer = new MutationObserver(injectResponsive);
			if (document.head) {
				injectResponsive();
			} else if (document.documentElement && document.documentElement.nodeType) {
				try { observer.observe(document.documentElement, { childList: true }); } catch (e) {}
			} else if (document && document.nodeType) {
				try { observer.observe(document, { childList: true, subtree: true }); } catch (e) {}
			}
			document.addEventListener('DOMContentLoaded', function() {
				injectResponsive();
				try { observer.disconnect(); } catch (e) {}
			}, { once: true });
		});

		// Native Spell Check for textareas (macOS NSSpellChecker, Windows ISpellCheckProvider, Linux GTK)
		waRunModule('spellcheck', function() {
			var spellCheckEnabled = true;
			var spellCheckLang = 'auto';

			function applySpellCheck(el) {
				if (!el || el.nodeType !== 1 || el.dataset.spellCheckInitialized) return;
				el.dataset.spellCheckInitialized = 'true';
				el.spellcheck = spellCheckEnabled;
				if (spellCheckLang !== 'auto') {
					el.lang = spellCheckLang;
				}
			}

			function enableSpellCheckOnTextareas(scope) {
				var selector = 'textarea[contenteditable="true"], div[contenteditable="true"][role="textbox"], textarea';
				var root = (scope && scope.querySelectorAll) ? scope : document;
				try {
					if (scope && scope.matches && scope.matches(selector)) applySpellCheck(scope);
					var textareas = root.querySelectorAll(selector);
					for (var i = 0; i < textareas.length; i++) applySpellCheck(textareas[i]);
				} catch (e) {}
			}

			function initSpellCheck() {
				// Initial enable
				enableSpellCheckOnTextareas();

				// Watch for new textareas (WhatsApp Web is SPA). The chat list is
				// virtualized, so scrolling continuously adds and removes rows. The old
				// version ran a document-wide querySelectorAll for every single added
				// node, which is what made long chat-list scrolls stutter. Coalesce to
				// one pass per animation frame and only for subtrees that can hold
				// editable text.
				var spellCheckScheduled = false;
				var pendingSpellRoots = [];
				function spellCheckRelevant(node) {
					if (!node || node.nodeType !== 1) return false;
					try {
						return !!(node.matches && node.matches('[contenteditable="true"], textarea')) ||
							!!(node.querySelector && node.querySelector('[contenteditable="true"], textarea'));
					} catch (e) {
						return false;
					}
				}
				function runSpellCheckScan() {
					spellCheckScheduled = false;
					var roots = pendingSpellRoots.splice(0, pendingSpellRoots.length);
					if (shouldPauseBackgroundWork()) return;
					for (var r = 0; r < roots.length; r++) enableSpellCheckOnTextareas(roots[r]);
				}
				function scheduleSpellCheck() {
					if (spellCheckScheduled || pendingSpellRoots.length === 0) return;
					spellCheckScheduled = true;
					requestAnimationFrame(runSpellCheckScan);
				}
				var observer = new MutationObserver(function(mutations) {
					if (shouldPauseBackgroundWork()) return;
					for (var i = 0; i < mutations.length && pendingSpellRoots.length < 12; i++) {
						var added = mutations[i].addedNodes;
						for (var j = 0; j < added.length && pendingSpellRoots.length < 12; j++) {
							if (spellCheckRelevant(added[j])) pendingSpellRoots.push(added[j]);
						}
					}
					scheduleSpellCheck();
				});
				var target = document.body || document.documentElement || document;
				if (target && target.nodeType) {
					try { observer.observe(target, { childList: true, subtree: true }); } catch (e) {}
				}

				function refreshSpellCheck() {
					if (!document.hidden) enableSpellCheckOnTextareas();
				}
				window.addEventListener('popstate', refreshSpellCheck);
				window.addEventListener('hashchange', refreshSpellCheck);
				document.addEventListener('visibilitychange', refreshSpellCheck);
			}

			// Expose toggle for settings
			window.toggleSpellCheck = function(enabled) {
				spellCheckEnabled = !!enabled;
				enableSpellCheckOnTextareas();
				if (window.setSpellCheckEnabledNative) {
					window.setSpellCheckEnabledNative(spellCheckEnabled);
				}
			};

			window.setSpellCheckLanguage = function(lang) {
				spellCheckLang = lang;
				enableSpellCheckOnTextareas();
			};

			if (document.readyState === 'loading') {
				document.addEventListener('DOMContentLoaded', initSpellCheck);
			} else {
				initSpellCheck();
			}
		});

		// Context Menu: Search/Translate selected text
		waRunModule('context-menu', function() {
			var contextMenu = null;
			var lastSelection = '';
			var lastSelectionRect = null;

			function createContextMenu() {
				if (contextMenu) return;
				contextMenu = document.createElement('div');
				contextMenu.id = 'wa-context-menu';
				contextMenu.style.cssText = 'position:fixed;z-index:9999999;background:#202c33;border:1px solid #2a3942;border-radius:8px;padding:6px 0;box-shadow:0 8px 24px rgba(0,0,0,0.4);min-width:180px;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",system-ui,sans-serif;font-size:13px;color:#e9edef;';
				contextMenu.innerHTML = '' +
					'<div class="wa-cm-item" data-action="search" style="padding:8px 16px;cursor:pointer;display:flex;align-items:center;gap:10px;">' +
					'  <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" style="color:#00a884;"><circle cx="11" cy="11" r="8"></circle><line x1="21" y1="21" x2="16.65" y2="16.65"></line></svg>' +
					'  <span>Search on Google</span>' +
					'</div>' +
					'<div class="wa-cm-item" data-action="translate" style="padding:8px 16px;cursor:pointer;display:flex;align-items:center;gap:10px;">' +
					'  <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" style="color:#00a884;"><path d="M21 11.5a8.38 8.38 0 0 1-.9 3.8 8.5 8.5 0 0 1-7.6 4.7 8.38 8.38 0 0 1-3.8-.9L3 21l1.9-5.7a8.38 8.38 0 0 1-.9-3.8 8.5 8.5 0 0 1 4.7-7.6 8.38 8.38 0 0 1 3.8.9h.5a8.48 8.48 0 0 1 8 8v.5z"></path><line x1="12" y1="12" x2="12" y2="12"></line></svg>' +
					'  <span>Translate</span>' +
					'</div>' +
					'<hr style="margin:6px 8px;border:none;border-top:1px solid #2a3942;">' +
					'<div class="wa-cm-item" data-action="copy" style="padding:8px 16px;cursor:pointer;display:flex;align-items:center;gap:10px;">' +
					'  <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" style="color:#8696a0;"><rect x="9" y="9" width="13" height="13" rx="2" ry="2"></rect><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"></path></svg>' +
					'  <span>Copy</span>' +
					'</div>';
				var parent = document.body || document.documentElement;
				if (parent) parent.appendChild(contextMenu);

				contextMenu.querySelectorAll('.wa-cm-item').forEach(function(item) {
					item.addEventListener('mouseenter', function() {
						this.style.background = '#2a3942';
					});
					item.addEventListener('mouseleave', function() {
						this.style.background = 'transparent';
					});
					item.addEventListener('click', function() {
						var action = this.dataset.action;
						handleContextAction(action);
						hideContextMenu();
					});
				});

				document.addEventListener('click', hideContextMenu, true);
				document.addEventListener('scroll', hideContextMenu, true);
			}

			function showContextMenu(x, y, text) {
				createContextMenu();
				lastSelection = text;
				contextMenu.style.left = x + 'px';
				contextMenu.style.top = y + 'px';
				contextMenu.style.display = 'block';
			}

			function hideContextMenu() {
				if (contextMenu) {
					contextMenu.style.display = 'none';
				}
			}

			function handleContextAction(action) {
				if (!lastSelection) return;
				var encoded = encodeURIComponent(lastSelection);
				if (action === 'search') {
					window.openExternalLink && window.openExternalLink('https://www.google.com/search?q=' + encoded);
				} else if (action === 'translate') {
					window.openExternalLink && window.openExternalLink('https://translate.google.com/?sl=auto&tl=id&text=' + encoded + '&op=translate');
				} else if (action === 'copy') {
					navigator.clipboard.writeText(lastSelection).then(function() {
						if (window.showFloatingToast) window.showFloatingToast('📋 Copied to clipboard');
					});
				}
			}

			function getSelectedText() {
				var selection = window.getSelection();
				if (!selection || selection.rangeCount === 0) return '';
				var text = selection.toString().trim();
				return text.length > 0 && text.length < 500 ? text : '';
			}

			function onContextMenu(e) {
				var text = getSelectedText();
				if (text) {
					e.preventDefault();
					showContextMenu(e.clientX, e.clientY, text);
				}
			}

			document.addEventListener('contextmenu', onContextMenu, true);

			// Also show on long-press for touch devices
			var longPressTimer = null;
			document.addEventListener('touchstart', function(e) {
				var text = getSelectedText();
				if (text) {
					longPressTimer = setTimeout(function() {
						var touch = e.touches[0];
						showContextMenu(touch.clientX, touch.clientY, text);
					}, 500);
				}
			}, { passive: true });
			document.addEventListener('touchend', function() {
				if (longPressTimer) clearTimeout(longPressTimer);
			});
			document.addEventListener('touchmove', function() {
				if (longPressTimer) clearTimeout(longPressTimer);
			});
		});

		// Only retain the current page's recent downloads, never attachment data.
		var recentDownloads = new Map();
		function rememberDownload(path) {
			if (!path) return;
			recentDownloads.delete(path);
			recentDownloads.set(path, path.split(/[\\/]/).pop());
			if (recentDownloads.size > 50) recentDownloads.delete(recentDownloads.keys().next().value);
			window.dispatchEvent(new Event('wa-download-saved'));
		}

		// Automatic Download & Document Preview Interceptor for Chat Files & Media
		waRunModule('document-viewer', function() {
			var activeDownloadKeys = Object.create(null);
			// Paths the saver has already reported in this session. The Go saver
			// returns the path of an existing byte-identical file instead of
			// writing a second copy, so seeing the same path a second time means
			// the content was already on disk and the toast should say so.
			var savedDownloadPaths = Object.create(null);

			function downloadRequestKey(href, filename) {
				return String(filename || '') + '\n' + String(href || '');
			}

			function releaseDownloadRequest(requestKey, immediately) {
				delete activeDownloadKeys[requestKey];
			}

			// Toast action: opens the downloads folder in Finder/Explorer.
			function openFolderAction() {
				if (!window.openDownloadDirNative) return null;
				return {
					label: 'Open folder',
					onClick: function() { window.openDownloadDirNative(); }
				};
			}

			function markDownloadComplete(requestKey, savedPath) {
				releaseDownloadRequest(requestKey);
				rememberDownload(savedPath);
				if (Object.keys(savedDownloadPaths).length > 100) delete savedDownloadPaths[Object.keys(savedDownloadPaths)[0]];
				// Tell the badge layer this filename is now on disk so the next
				// scan badges it without a redundant native stat.
				var savedBase = (savedPath || '').split(/[\\/]/).pop();
				if (savedBase && window.__waMarkSaved) window.__waMarkSaved(savedBase);

			}

			function isDocumentFileName(name) {
				if (!name) return false;
				var ext = name.toLowerCase();
				return ext.endsWith('.pdf') || ext.endsWith('.doc') || ext.endsWith('.docx') ||
					   ext.endsWith('.xls') || ext.endsWith('.xlsx') || ext.endsWith('.ppt') ||
					   ext.endsWith('.pptx') || ext.endsWith('.txt') || ext.endsWith('.csv') ||
					   ext.endsWith('.rtf');
			}

			// Stream blobs across the native bridge in bounded chunks. Passing one
			// data URL for a large video duplicated the entire payload in WebKit/
			// WebView2, the bridge, and Go, commonly ending in a failed or 0-byte save.
			function saveBlobChunked(blob, filename, preview) {
				var id = 'dl-' + Date.now().toString(36) + '-' + Math.random().toString(36).slice(2);
				var chunkSize = 256 * 1024;
				if (!window.beginChunkedDownloadNative || !window.appendDownloadChunkNative || !window.finishChunkedDownloadNative) {
					return Promise.reject(new Error('chunked download bridge unavailable'));
				}
				window.__waTransfers = (window.__waTransfers || 0) + 1;
				return window.beginChunkedDownloadNative(id, filename).then(function(ok) {
					if (!ok) throw new Error('could not start download');
					function sendChunk(offset) {
						if (offset >= blob.size) return preview ? window.quickLookNative(id) : window.finishChunkedDownloadNative(id);
						return blob.slice(offset, Math.min(offset + chunkSize, blob.size)).arrayBuffer().then(function(buffer) {
							var bytes = new Uint8Array(buffer);
							var binary = '';
						for (var i = 0; i < bytes.length; i++) binary += String.fromCharCode(bytes[i]);
						return window.appendDownloadChunkNative(id, btoa(binary)).then(function(accepted) {
							if (!accepted) throw new Error('native side rejected a download chunk');
							return sendChunk(offset + bytes.length);
						});
					});
				}
				return sendChunk(0);
				}).catch(function(err) {
					if (window.abortChunkedDownloadNative) window.abortChunkedDownloadNative(id);
					throw err;
				}).finally(function() { window.__waTransfers--; });
			}
			window.saveBlobToDiskChunked = saveBlobChunked;

			function captureDownload(href, filename, shouldAutoOpen) {
				filename = resolveDownloadFilename(filename, '');
				var isDoc = isDocumentFileName(filename);
				if (shouldAutoOpen === undefined) {
					shouldAutoOpen = isDoc;
				}
				var requestKey = downloadRequestKey(href, filename);
				var existingRequest = activeDownloadKeys[requestKey];
				if (existingRequest && existingRequest.status === 'downloading') {
					return;
				}
				activeDownloadKeys[requestKey] = { status: 'downloading' };

				showFloatingToast(shouldAutoOpen ? ('📄 Opening preview: ' + filename + '...') : ('⏳ Downloading: ' + filename + '...'));
				fetch(href)
					.then(function(response) {
						if (!response || response.ok === false) throw new Error('Attachment unavailable');
						filename = resolveDownloadFilename(filename, response.headers.get('Content-Disposition'));
						return response.blob();
					})
					.then(function(blob) {
						if (!blob) {
							releaseDownloadRequest(requestKey);
							return;
						}
						var isPdf = filename.toLowerCase().endsWith('.pdf');
						var previewBlob = isPdf ? blob.slice(0, blob.size, 'application/pdf') : blob;
						var ownedBlobUrl = isPdf && shouldAutoOpen ? origCreateObjectURL(previewBlob) : '';
						if (shouldAutoOpen) {
							releaseDownloadRequest(requestKey);
							previewAttachment(filename, blob, ownedBlobUrl);
							return;
						}
						saveBlobChunked(blob, filename).then(async function(savedPath) {
									if (savedPath) {
										var alreadySaved = savedDownloadPaths[savedPath] === true;
										savedDownloadPaths[savedPath] = true;
										markDownloadComplete(requestKey, savedPath);
										var relocated = window.getLastDownloadIssueNative ? await window.getLastDownloadIssueNative() : '';
										showFloatingToast(relocated ? ('💾 Saved to the default folder: ' + filename)
											: (alreadySaved ? ('📄 Already saved: ' + filename) : ('💾 Saved successfully: ' + filename)), openFolderAction());
									} else {
										if (ownedBlobUrl) URL.revokeObjectURL(ownedBlobUrl);
										var reason = window.getLastDownloadIssueNative ? await window.getLastDownloadIssueNative() : '';
										waDiag('download', 'save failed for ' + filename + (reason ? (': ' + reason) : ' (no reason reported)'));
										showFloatingToast('❌ Failed to save file.' + (reason ? (' — ' + reason) : ''));
										releaseDownloadRequest(requestKey);
									}
								}).catch(async function(err) {
									if (ownedBlobUrl) URL.revokeObjectURL(ownedBlobUrl);
									var reason = window.getLastDownloadIssueNative ? await window.getLastDownloadIssueNative() : '';
									waDiag('download', 'chunked save failed for ' + filename + ': ' + String(err));
									showFloatingToast('❌ Error saving file.' + (reason ? (' — ' + reason) : ''));
									releaseDownloadRequest(requestKey);
								});
					})
					.catch(function(err) {
						console.error('Download intercept fetch error:', err);
						releaseDownloadRequest(requestKey);
					});
			}

			var forwardingDocumentDownload = false;
			var pendingViewerDownloadClick = false;
			var viewerDownloadSelector = [
				'button[data-testid*="download"]',
				'[role="button"][data-testid*="download"]',
				'button[aria-label*="Download" i]',
				'button[aria-label*="Unduh" i]',
				'[role="button"][aria-label*="Download" i]',
				'[role="button"][aria-label*="Unduh" i]',
				'button[title*="Download" i]',
				'button[title*="Unduh" i]',
				'[data-icon="download"]',
				'[data-icon="download-refreshed"]',
				'[data-icon*="download"]'
			].join(',');
			function isExplicitDownloadMenuItem(target) {
				if (!target || !target.closest) return false;
				var item = target.closest('[role="menuitem"]');
				if (!item) return false;
				var label = (item.getAttribute('aria-label') || item.getAttribute('title') || item.innerText || '')
					.replace(/\s+/g, ' ').trim();
				return /^(download|unduh)$/i.test(label);
			}
			// Records "the user asked to download this, not to preview it".
			// That marker suppresses the in-app preview, so it must only be set
			// by a genuine download gesture. A click we forwarded ourselves out
			// of a document bubble is the opposite — the user opened the
			// document — and marking it here is exactly how opening a PDF ended
			// up showing WhatsApp's built-in viewer instead of ours (#70).
			function markExplicitDownload() {
				if (forwardingDocumentDownload) return;
				lastExplicitDownloadAt = Date.now();
			}
			document.addEventListener('click', function(e) {
				var target = e.target;
				if (!target || !target.closest || forwardingDocumentDownload) return;
				var download = target.closest(viewerDownloadSelector);
				var menu = isExplicitDownloadMenuItem(target);
				// WhatsApp labels the entire attachment card "Download <filename>".
				// Keep the separate arrow, menu and viewer actions as explicit saves.
				if (!menu && extractDocumentName(target) && !target.closest('[data-testid="media-viewer"]') &&
					!target.closest('[data-icon*="download"]') && (!download || download.querySelector('[data-icon*="download"]') && download.textContent.trim())) {
					lastExplicitDownloadAt = 0;
					return;
				}
				if (download || menu) {
					markExplicitDownload();
				}
			}, true);

			function findVisibleViewerDownloadControl() {
				var candidates = document.querySelectorAll(viewerDownloadSelector);
				var best = null;
				var bestScore = -1;
				for (var i = 0; i < candidates.length; i++) {
					var raw = candidates[i];
					if (raw.closest && raw.closest('#wa-doc-modal-overlay')) continue;
					var control = (raw.closest && raw.closest('button, a, [role="button"]')) || raw;
					var rect = control.getBoundingClientRect();
					if (rect.width < 8 || rect.height < 8 || rect.bottom <= 0 || rect.right <= 0 ||
						rect.top >= window.innerHeight || rect.left >= window.innerWidth) continue;
					var style = window.getComputedStyle(control);
					if (style.display === 'none' || style.visibility === 'hidden' || Number(style.opacity) === 0) continue;

					var score = 0;
					if (rect.top < window.innerHeight * 0.3) score += 4;
					if (rect.left > window.innerWidth * 0.55) score += 3;
					if (control.closest && control.closest('[role="dialog"], [data-testid*="viewer"], header, [role="toolbar"]')) score += 5;
					if (score > bestScore) {
						best = control;
						bestScore = score;
					}
				}
				return bestScore >= 4 ? best : null;
			}

			function triggerVisibleViewerDownload() {
				if (pendingViewerDownloadClick || !isRecentPDFIntent()) return false;
				var control = findVisibleViewerDownloadControl();
				if (!control) return false;
				pendingViewerDownloadClick = true;
				control.click();
				setTimeout(function() { pendingViewerDownloadClick = false; }, 1500);
				return true;
			}

			function findDocumentDownloadControl(start) {
				var selector = 'a[download], button[data-testid*="download"], [role="button"][data-testid*="download"], button[aria-label*="Unduh"], button[aria-label*="Download"], [role="button"][aria-label*="Unduh"], [role="button"][aria-label*="Download"], [data-icon="download"], [data-icon="download-refreshed"]';
				var node = start;
				for (var depth = 0; node && node !== document.body && depth < 12; depth++, node = node.parentElement) {
					var found = node.querySelector && node.querySelector(selector);
					if (found) return found.closest('button, a, [role="button"]') || found;
				}
				return null;
			}

			// Did this download come from OPENING a document (clicking its bubble)
			// rather than from a Download button or menu item? WhatsApp Web now
			// delivers an opened document through the same download anchor as an
			// explicit download, so the anchor alone cannot tell them apart. The
			// gesture can: a bubble click records the document's name, while a
			// Download control records an explicit download. Treating every
			// anchor as explicit is why opened documents were saved but never
			// previewed.
			function bubbleIntentFor(name) {
				if (!lastClickedDocName || !isDocumentFileName(lastClickedDocName)) return false;
				var age = Date.now() - lastDocumentIntentAt;
				// The document the user clicked: allow for a large file taking a
				// while to arrive. Any other name only counts right after a click.
				var same = cleanDownloadFilename(lastClickedDocName).toLowerCase() === cleanDownloadFilename(name).toLowerCase();
				return age < (same ? 120000 : 20000);
			}

			function downloadOpensDocument(name) {
				return isDocumentFileName(name) && bubbleIntentFor(name) && !isRecentExplicitDownload();
			}

			function startAnchorDownload(href, name, via) {
				var opens = downloadOpensDocument(name);
				var reason = opens ? 'preview' : 'save only';
				// Never open the same document twice in a row: dismissing
				// WhatsApp's viewer can make it hand the file over again.
				if (opens && name === lastDocPreviewName && (Date.now() - lastDocPreviewAt) < docPreviewCooldownMs) {
					opens = false;
					reason = 'save only (already previewed)';
				}
				waDiag('download', via + ': ' + name + ' -> ' + reason +
					' (bubble intent=' + bubbleIntentFor(name) + ', explicit=' + isRecentExplicitDownload() + ')');
				if (opens) {
					lastDocPreviewName = name;
					lastDocPreviewAt = Date.now();
				} else {
					if (!isDocumentFileName(name) || !bubbleIntentFor(name)) {
						markExplicitDownload();
					}
					lastClickedDocName = '';
					lastDocumentIntentAt = 0;
				}
				captureDownload(href, name, opens);
			}

			// Hook 1: Override HTMLAnchorElement.prototype.click (programmatic downloads)
			var originalAnchorClick = HTMLAnchorElement.prototype.click;
			HTMLAnchorElement.prototype.click = function() {
				var downloadAttr = this.getAttribute('download');
				var href = this.href || this.getAttribute('href');
				if ((downloadAttr !== null || this.download) && href && (href.indexOf('blob:') === 0 || href.indexOf('data:') === 0)) {
					var name = resolveDownloadFilename(downloadAttr || this.download || lastClickedDocName || 'whatsapp_media', '');
					startAnchorDownload(href, name, 'anchor');
					return;
				}
				return originalAnchorClick.apply(this, arguments);
			};

			// Hook 2: User click event capturing (direct clicks on <a> with download)
			document.addEventListener('click', function(e) {
				var target = e.target;
				while (target && target !== document.body) {
					if (target.tagName === 'A') {
						var downloadAttr = target.getAttribute('download');
						var href = target.href || target.getAttribute('href');
						if ((downloadAttr !== null || target.download) && href && (href.indexOf('blob:') === 0 || href.indexOf('data:') === 0)) {
							e.preventDefault();
							e.stopPropagation();
							var name = resolveDownloadFilename(downloadAttr || target.download || lastClickedDocName || 'whatsapp_media', '');
							startAnchorDownload(href, name, 'link click');
							return;
						}
					}
					target = target.parentElement;
				}
			}, true);

			// Hook 3: Watch document bubble clicks in chat to handle viewer spinner
			document.addEventListener('click', function(e) {
				if (forwardingDocumentDownload) return;
				var el = e.target;
				if (!el) return;

				// Completely ignore clicks inside media-viewer or custom modal overlay
				if (typeof el.closest === 'function') {
					if (el.closest('[data-testid="media-viewer"]') || el.closest('#wa-doc-modal-overlay')) {
						return;
					}
				}

				var foundName = extractDocumentName(el);
				var clickedDoc = !!foundName;

				if (clickedDoc) {
					lastClickedDocName = foundName;
					lastDocumentIntentAt = Date.now();
					if (isDocumentFileName(foundName)) {
						var directDownload = findDocumentDownloadControl(el);
						if (directDownload && !directDownload.contains(el)) {
							e.preventDefault();
							e.stopImmediatePropagation();
							forwardingDocumentDownload = true;
							directDownload.click();
							forwardingDocumentDownload = false;
							return;
						}
					}

					var checkCount = 0;
					var checkTimer = setInterval(function() {
						if (shouldPauseBackgroundWork()) {
							clearInterval(checkTimer);
							return;
						}
						checkCount++;
						if (checkCount > 30) {
							clearInterval(checkTimer);
							return;
						}

						if (triggerVisibleViewerDownload()) {
							clearInterval(checkTimer);
						}
					}, 200);
				}
			}, true);

			// Hook 4: MutationObserver to auto-dismiss stuck media viewer and trigger download/preview.
			// This observes the whole document body (subtree), which also churns heavily while
			// the chat list is scrolled, so coalesce to at most one check per animation frame
			// instead of running on every individual mutation batch.
			var viewerCheckScheduled = false;
			var viewerObserver = new MutationObserver(function() {
				if (shouldPauseBackgroundWork() || !isRecentPDFIntent() || viewerCheckScheduled) return;
				viewerCheckScheduled = true;
				requestAnimationFrame(function() {
					viewerCheckScheduled = false;
					if (!isRecentPDFIntent()) return;
					if (!document.getElementById('wa-doc-modal-overlay')) triggerVisibleViewerDownload();
				});
			});

			function initViewerObserver() {
				var target = document.body || document.documentElement || document;
				if (target && target.nodeType) {
					try { viewerObserver.observe(target, { childList: true, subtree: true }); } catch (e) {}
				} else {
					document.addEventListener('DOMContentLoaded', initViewerObserver, { once: true });
				}
			}
			initViewerObserver();
		});

		// "Saved to disk" badges on the Media/Docs panel. WhatsApp has no notion
		// of local downloads, so bridge it: for each document/media item shown in
		// the all-chats panel, check whether the same filename exists in the
		// configured downloads folder and tag it with a small green check.
		waRunModule('saved-badges', function() {
			var savedScanQueued = false;
			var lastSavedScanAt = 0;
			var savedCache = new Map();
			var savedPending = Object.create(null);
			function rememberSaved(name, exists) {
				savedCache.delete(name);
				if (savedCache.size >= 256) savedCache.delete(savedCache.keys().next().value);
				savedCache.set(name, {exists: exists, until: Date.now() + (exists ? 60000 : 10000)});
			}
			var badgeStyle = 'display:inline-flex;align-items:center;gap:2px;margin-left:6px;padding:0 6px;border-radius:8px;' +
				'font-size:10px;font-weight:600;line-height:14px;vertical-align:middle;background:rgba(6,174,116,.16);color:#06ae74;';

			function fileExistsOnDisk(name) {
				if (!name || !window.checkFileExistsNative) return Promise.resolve(false);
				var cached = savedCache.get(name);
				if (cached && cached.until > Date.now()) return Promise.resolve(cached.exists);
				// Coalesce concurrent lookups for the same name: repeated scans
				// while a check is in flight must not spam the native binding.
				if (savedPending[name]) return savedPending[name];
				var p = window.checkFileExistsNative(name).then(function(exists) {
					delete savedPending[name];
					rememberSaved(name, !!exists);
					return !!exists;
				}).catch(function() {
					delete savedPending[name];
					return false;
				});
				savedPending[name] = p;
				return p;
			}

			// Called by the download path so a just-saved file badges instantly.
			window.__waMarkSaved = function(name) {
				if (name) rememberSaved(name, true);
			};

			function findFileNameElement(el) {
				if (!el) return null;
				if (el.getAttribute && el.getAttribute('title')) return el;
				return el.querySelector && el.querySelector('span[title], div[title]');
			}

			function decorateItem(el, name, filenameEl) {
				if (el.__waSavedBadge) return;
				fileExistsOnDisk(name).then(function(exists) {
					if (!exists) return;
					el.__waSavedBadge = true;
					var badge = document.createElement('span');
					badge.className = 'wa-saved-badge';
					badge.setAttribute('aria-label', 'Already saved to downloads folder');
					badge.style.cssText = badgeStyle;
					badge.textContent = '✓ Saved';
					// Attach the badge to the filename element so it follows the
					// incoming/outgoing bubble instead of landing at the row's left edge.
					var host = filenameEl || el.querySelector('[data-testid="cell-frame-container"], .copyable-text') || el;
					host.style.position = host.style.position || 'relative';
					host.appendChild(badge);
				});
			}

			function itemFileName(el) {
				var titleEl = findFileNameElement(el);
				var t = titleEl ? (titleEl.getAttribute('title') || '') : '';
				if (!t) return '';
				var m = t.match(/([^\n\r<>]{1,180}\.(pdf|docx?|xlsx?|pptx?|txt|csv|rtf|zip|mp4|mkv|mov|mp3|wav|jpe?g|png|webp|heic))\b/i);
				return m ? m[1].trim() : '';
			}

			function scanPanel() {
				// Only scan where items can actually be seen: the open media/docs
				// panel (dialog/viewer) or the current chat pane. Scanning the
				// whole document on every chat-list mutation is exactly the
				// background churn this app is supposed to avoid.
				var scope = document.querySelector('[role="dialog"], [data-testid="media-viewer"]') ||
					document.getElementById('main');
				if (!scope) return;
				var rows = scope.querySelectorAll('[role="row"], [data-testid="cell-frame-outer"], .message-in, .message-out');
				for (var i = 0; i < rows.length; i++) {
					var row = rows[i];
					if (row.__waSavedBadge) continue;
					var name = itemFileName(row);
					if (name) decorateItem(row, name, findFileNameElement(row));
				}
			}

			function scheduleScan() {
				if (savedScanQueued || shouldPauseBackgroundWork()) return;
				// Hard throttle: the panel observer fires on every DOM mutation
				// while WhatsApp virtualizes lists; 2s between scans is plenty
				// for a "saved" badge that is purely informational.
				var now = Date.now();
				if (now - lastSavedScanAt < 2000) return;
				savedScanQueued = true;
				requestAnimationFrame(function() {
					savedScanQueued = false;
					lastSavedScanAt = Date.now();
					scanPanel();
				});
			}

			// Observe only where badges can appear (open dialog/viewer or the
			// chat pane). Chat-list churn in #pane-side never needs a rescan,
			// so ignore mutations outside the relevant scope entirely.
			function panelMutationRelevant(muts) {
				for (var i = 0; i < muts.length; i++) {
					var t = muts[i].target;
					if (t && t.closest) {
						try {
							if (t.closest('#main, [role="dialog"], [data-testid="media-viewer"], #wa-doc-modal-overlay')) return true;
						} catch (e) {}
					}
				}
				return false;
			}
			var panelObserver = new MutationObserver(function(muts) {
				if (!savedScanQueued && !shouldPauseBackgroundWork() && panelMutationRelevant(muts)) scheduleScan();
			});
			function watchRoot() {
				if (document.hidden) return;
				var root = document.body || document.documentElement || document;
				if (root && root.nodeType) {
					try { panelObserver.observe(root, { childList: true, subtree: true }); } catch (e) {}
				}
			}
			function startBadges() {
				if (window.__waSessionState !== 'signed-in' && window.reportSessionStateNative) return;
				window.removeEventListener('wa-session-change', startBadges);
				document.addEventListener('visibilitychange', function() {
					if (document.hidden) panelObserver.disconnect();
					else { watchRoot(); scheduleScan(); }
				});
				watchRoot();
				scheduleScan();
			}
			window.addEventListener('wa-session-change', startBadges);
			startBadges();
			document.addEventListener('click', function(e) {
				// Rescan when the user opens the media/docs panel from the toolbar.
				if (e.target && e.target.closest && e.target.closest('[data-testid="chat-menu"], [data-icon="default-image"], [data-icon="docs"], [data-icon="image"]')) {
					setTimeout(scheduleScan, 300);
				}
			}, true);
		});

		// Theme Manager, In-Flow Header Toolbar Button & Control Center Modal
		waRunModule('settings-modal', function() {
			var isMac = (__WA_GOOS === 'darwin') || (navigator.platform && navigator.platform.toUpperCase().indexOf('MAC') >= 0);
			var currentTheme = 'dark';
			var themeChoiceVersion = 0;
			var themeLoadStarted = false;
			var themeReloadTimer = null;
			var themeReapplyTimers = [];
			var themeStyle = null;
			var mediaPermissionCard = null;
			// Keep the engine's native MediaQueryList intact. Replacing matchMedia with
			// a partial object breaks framework listeners on some WebView2/WebKitGTK
			// versions and was the main cross-platform difference in theme switching.
			var origMatchMedia = window.matchMedia ? window.matchMedia.bind(window) : null;

			// --- Theme Management ---
			function getSystemIsDark() {
				if (origMatchMedia) {
					return origMatchMedia('(prefers-color-scheme: dark)').matches;
				}
				return true;
			}

			function applyThemeClasses(isDark) {
				var mode = isDark ? 'dark' : 'light';
				var opposite = isDark ? 'light' : 'dark';
				var root = document.documentElement;
				if (!root) return;
				root.classList.add(mode);
				root.classList.remove(opposite);
				root.setAttribute('data-theme', mode);
				root.setAttribute('data-wa-desk-theme', mode);
				root.style.colorScheme = mode;
				if (document.body) {
					document.body.classList.add(mode);
					document.body.classList.remove(opposite);
					document.body.setAttribute('data-theme', mode);
					document.body.setAttribute('data-wa-desk-theme', mode);
					document.body.style.colorScheme = mode;
				}
			}

			function ensureThemeStyle() {
				if (!themeStyle) themeStyle = document.getElementById('wa-desk-theme-style');
				if (!themeStyle) {
					themeStyle = document.createElement('style');
					themeStyle.id = 'wa-desk-theme-style';
					themeStyle.textContent = [
						'html[data-wa-desk-theme="light"], html[data-wa-desk-theme="light"] body { color-scheme: light !important; background: #f7f9fa !important; }',
						'html[data-wa-desk-theme="light"] #app, html[data-wa-desk-theme="light"] #side, html[data-wa-desk-theme="light"] #pane-side, html[data-wa-desk-theme="light"] #main { color-scheme: light !important; }'
					].join('\n');
					var target = document.head || document.documentElement;
					if (target) {
						target.appendChild(themeStyle);
					}
				}
			}

			function persistThemePreference(theme, isDark) {
				storageSet('system-theme-mode', theme === 'system' ? 'true' : 'false');
				storageSet('theme', JSON.stringify(theme === 'system' ? (isDark ? 'dark' : 'light') : theme));
				storageSet('wa-desk-theme', theme);
			}

			function scheduleThemeReapply() {
				while (themeReapplyTimers.length) clearTimeout(themeReapplyTimers.pop());
				[0, 350, 1200, 2600].forEach(function(delay) {
					themeReapplyTimers.push(setTimeout(function() {
						var isDark = currentTheme === 'system' ? getSystemIsDark() : currentTheme === 'dark';
						applyThemeClasses(isDark);
						persistThemePreference(currentTheme, isDark);
						if (window.syncToolbarBtnTheme) window.syncToolbarBtnTheme(isDark);
						if (window.syncRailSettingsBtnTheme) window.syncRailSettingsBtnTheme(isDark);
					}, delay));
				});
			}

			function applyThemeToDOM(theme) {
				currentTheme = theme;
				var isDark = (theme === 'system') ? getSystemIsDark() : (theme === 'dark');

				// 1. Update the document immediately for our controls and current page.
				applyThemeClasses(isDark);
				ensureThemeStyle();

				// 2. Synchronize WhatsApp Web's own localStorage keys before its tree settles.
				persistThemePreference(theme, isDark);

				// 3. Update modal and toolbar button if visible
				if (window.syncModalTheme) {
					window.syncModalTheme(isDark);
				}
				if (window.syncToolbarBtnTheme) {
					window.syncToolbarBtnTheme(isDark);
				}
				if (window.syncRailSettingsBtnTheme) window.syncRailSettingsBtnTheme(isDark);

				// WhatsApp may finish mounting after our script. Reapply a small, bounded
				// number of times instead of observing body classes forever: that old
				// observer could enter a feedback loop and raise CPU on Windows/macOS.
				scheduleThemeReapply();
			}

			window.getAppTheme = function() {
				return currentTheme;
			};

			window.setAppTheme = function(theme) {
				if (theme !== 'dark' && theme !== 'light' && theme !== 'system') {
					theme = 'dark';
				}
				themeChoiceVersion++;
				applyThemeToDOM(theme);
				if (window.setAppThemeNative) {
					Promise.resolve(window.setAppThemeNative(theme)).catch(function() {});
				}
				showFloatingToast(theme === 'dark' ? 'Theme: Dark' : (theme === 'light' ? 'Theme: Light' : 'Theme: System'));
				// WhatsApp keeps theme state inside its running application tree. Reload
				// once after persisting the choice so every engine starts from the same
				// localStorage state instead of leaving part of the UI in the old theme.
				clearTimeout(themeReloadTimer);
				themeReloadTimer = setTimeout(function() {
					window.location.reload();
				}, 300);
			};

			// Listen for system appearance changes
			if (origMatchMedia) {
				var sysMedia = origMatchMedia.call(window, '(prefers-color-scheme: dark)');
				var onSysChange = function() {
					if (currentTheme === 'system') {
						applyThemeToDOM('system');
						if (window.setAppThemeNative) Promise.resolve(window.setAppThemeNative('system')).catch(function() {});
					}
				};
				if (sysMedia.addEventListener) {
					sysMedia.addEventListener('change', onSysChange);
				} else if (sysMedia.addListener) {
					sysMedia.addListener(onSysChange);
				}
			}

			// Load saved theme from native settings and keep synced
			function initTheme() {
				if (themeLoadStarted || !window.getAppThemeNative) return;
				themeLoadStarted = true;
				var requestVersion = themeChoiceVersion;
				window.getAppThemeNative().then(function(savedTheme) {
					if (requestVersion !== themeChoiceVersion) return;
					if (savedTheme) applyThemeToDOM(savedTheme);
				}).catch(function() {
					themeLoadStarted = false;
				});
			}
			initTheme();
			document.addEventListener('DOMContentLoaded', function() {
				initTheme();
				applyThemeToDOM(currentTheme);
			}, { once: true });

			// --- In-Flow Header Toolbar Button (Non-Floating, Clean WhatsApp Style) ---
			function injectHeaderToolbarBtn() {
				if (document.getElementById('wa-toolbar-settings-btn')) return;

				// Target WhatsApp Web's left header above chats
				var header = document.querySelector('#side header') || document.querySelector('header');
				if (!header) return;

				// Header descendants change frequently. Use its direct trailing child, not
				// querySelector('div:last-child'), which can select an invisible nested node.
				var actionsWrap = header.lastElementChild || header;
				if (!actionsWrap) return;

				var btn = document.createElement('button');
				btn.id = 'wa-toolbar-settings-btn';
				btn.setAttribute('aria-label', 'Settings & Controls');
				btn.title = 'Settings & Controls (' + (isMac ? 'Cmd' : 'Ctrl') + ' + ,)';
				btn.style.cssText = 'width:40px;height:40px;border-radius:50%;display:inline-flex;align-items:center;justify-content:center;background:transparent;border:none;cursor:pointer;outline:none;transition:background-color 0.15s ease, color 0.15s ease;flex-shrink:0;margin:0 2px;';
				btn.innerHTML = '<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">' +
					'<circle cx="12" cy="12" r="3"></circle>' +
					'<path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1 0 2.83 2 2 0 0 1-2.83 0l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-2 2 2 2 0 0 1-2-2v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83 0 2 2 0 0 1 0-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1-2-2 2 2 0 0 1 2-2h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 0-2.83 2 2 0 0 1 2.83 0l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 2-2 2 2 0 0 1 2 2v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 0 2 2 0 0 1 0 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 2 2 2 2 0 0 1-2 2h-.09a1.65 1.65 0 0 0-1.51 1z"></path>' +
					'</svg>';

				// The header lives outside WhatsApp Web's own dark/light class toggling on
				// <body>, so this button previously always kept the dark-theme icon color
				// even when the app was switched to Light. Keep its resting color in sync
				// with the current app theme instead of a hardcoded dark-mode gray.
				function restingIconColor() {
					var isDarkNow = currentTheme === 'system' ?
						(window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches) :
						(currentTheme === 'dark');
					return isDarkNow ? '#aebac1' : '#54656f';
				}
				btn.style.color = restingIconColor();
				window.syncToolbarBtnTheme = function() {
					btn.style.color = restingIconColor();
				};

				btn.onmouseenter = function() {
					btn.style.backgroundColor = document.body.classList.contains('dark') ? 'rgba(255,255,255,0.08)' : 'rgba(0,0,0,0.06)';
					btn.style.color = document.body.classList.contains('dark') ? '#e9edef' : '#111b21';
				};
				btn.onmouseleave = function() {
					btn.style.backgroundColor = 'transparent';
					btn.style.color = restingIconColor();
				};
				btn.onclick = function(e) {
					e.stopPropagation();
					window.showSettingsModal();
				};

				actionsWrap.appendChild(btn);
			}

			function isElementVisible(el) {
				if (!el || !el.isConnected) return false;
				var rect = el.getBoundingClientRect();
				if (rect.width <= 0 || rect.height <= 0) return false;
				var style = window.getComputedStyle(el);
				if (style.display === 'none' || style.visibility === 'hidden' || style.opacity === '0') return false;
				var docEl = document.documentElement;
				var vh = window.innerHeight || (docEl && docEl.clientHeight) || 800;
				var vw = window.innerWidth || (docEl && docEl.clientWidth) || 1200;
				if (rect.bottom <= 0 || rect.right <= 0 || rect.top >= vh || rect.left >= vw) return false;
				var p = el.parentElement;
				while (p && p !== document.body && p !== document.documentElement) {
					var ps = window.getComputedStyle(p);
					if (ps && (ps.overflow === 'hidden' || ps.overflowX === 'hidden' || ps.overflowY === 'hidden')) {
						var pr = p.getBoundingClientRect();
						if (rect.bottom <= pr.top || rect.top >= pr.bottom || rect.right <= pr.left || rect.left >= pr.right) {
							return false;
						}
					}
					p = p.parentElement;
				}
				return true;
			}

			// Keep one compact Settings control in the left rail. Header content is
			// routinely rebuilt by WhatsApp, so the rail control exists as a
			// safety net — but it must stay hidden while the header button is
			// present and visible, otherwise the user sees two identical gears.
			function ensureSettingsFallback() {
				var headerButton = document.getElementById('wa-toolbar-settings-btn');
				var headerVisible = isElementVisible(headerButton);
				var fallback = document.getElementById('wa-settings-fallback-btn');
				if (fallback) {
					fallback.setAttribute('data-header-settings-visible', headerVisible ? 'true' : 'false');
					// Hide the rail control whenever the header button works.
					fallback.style.display = headerVisible ? 'none' : 'inline-flex';
					if (window.__waRecheckEmergencySettings) window.__waRecheckEmergencySettings();
					return;
				}
				if (!document.body) return;
				fallback = document.createElement('button');
				fallback.id = 'wa-settings-fallback-btn';
				fallback.type = 'button';
				fallback.setAttribute('aria-label', 'Open Settings and Controls');
				fallback.title = 'Settings & Controls (' + (isMac ? 'Cmd' : 'Ctrl') + ' + ,)';
				fallback.innerHTML = '<svg width="21" height="21" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"></circle><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1 0 2.83 2 2 0 0 1-2.83 0l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-2 2 2 2 0 0 1-2-2v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83 0 2 2 0 0 1 0-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1-2-2 2 2 0 0 1 2-2h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 0-2.83 2 2 0 0 1 2.83 0l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 2-2 2 2 0 0 1 2 2v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 0 2 2 0 0 1 0 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 2 2 2 2 0 0 1-2 2h-.09a1.65 1.65 0 0 0-1.51 1z"></path></svg>';
				fallback.style.cssText = 'position:fixed;left:14px;bottom:14px;z-index:9999998;width:38px;height:38px;padding:0;display:inline-flex;align-items:center;justify-content:center;border:1px solid rgba(134,150,160,.45);border-radius:50%;background:#111b21;color:#aebac1;cursor:pointer;box-shadow:0 4px 12px rgba(0,0,0,.3);';
				fallback.setAttribute('data-header-settings-visible', headerVisible ? 'true' : 'false');
				// Only visible when the header button is missing or unusable.
				fallback.style.display = headerVisible ? 'none' : 'inline-flex';
				if (window.__waRecheckEmergencySettings) window.__waRecheckEmergencySettings();
				window.syncRailSettingsBtnTheme = function(isDark) {
					fallback.style.background = isDark ? '#111b21' : '#ffffff';
					fallback.style.color = isDark ? '#aebac1' : '#54656f';
					fallback.style.borderColor = isDark ? 'rgba(134,150,160,.45)' : 'rgba(84,101,111,.28)';
				};
				window.syncRailSettingsBtnTheme(currentTheme === 'system' ? getSystemIsDark() : currentTheme === 'dark');
				fallback.onclick = function(e) {
					e.preventDefault();
					e.stopPropagation();
					window.showSettingsModal();
				};
				document.body.appendChild(fallback);
			}

			function ensureSettingsEntryPoints() {
				injectHeaderToolbarBtn();
				// A button injected in this same tick has not been laid out yet:
				// getBoundingClientRect() is still 0x0, so isElementVisible would
				// report "hidden" and wrongly reveal the rail fallback. Re-check
				// on the next frame, when the header button has real geometry.
				requestAnimationFrame(ensureSettingsFallback);
			}

			ensureSettingsEntryPoints();
			document.addEventListener('DOMContentLoaded', function() {
				ensureSettingsEntryPoints();
				setTimeout(ensureSettingsEntryPoints, 600);
			});
			window.addEventListener('load', ensureSettingsEntryPoints);
			// WhatsApp rebuilds its header when switching chats, dropping our
			// button. Watch only #side/header region changes (rAF-coalesced)
			// instead of scanning the whole page every 2 seconds forever.
			var toolbarCheckQueued = false;
			var toolbarNarrowed = false;
			var toolbarObserver = new MutationObserver(function() {
				if (toolbarCheckQueued) return;
				toolbarCheckQueued = true;
					requestAnimationFrame(function() {
						toolbarCheckQueued = false;
						// Re-evaluate on any header change: the toolbar button may
						// have been dropped (needs re-injection) or may have become
						// hidden/clipped (rail fallback must take over). Checking the
						// visibility too is what keeps exactly one gear on screen.
						var headerButton = document.getElementById('wa-toolbar-settings-btn');
						if (!headerButton || !isElementVisible(headerButton)) {
							ensureSettingsEntryPoints();
						}
						// Narrow the observed root once the header exists.
						if (!toolbarNarrowed) {
							var hdr = document.querySelector('#side header');
							if (hdr && hdr.nodeType) {
								toolbarNarrowed = true;
								try {
									toolbarObserver.disconnect();
									toolbarObserver.observe(hdr, { childList: true, subtree: true });
								} catch (e) {}
							}
						}
					});
			});
			function watchToolbarRoot() {
				if (document.hidden) return;
				// Prefer the header itself: the chat list churns constantly and
				// never affects our button. Fall back to #side, then body, and
				// narrow down to the header as soon as it exists.
				var root = document.querySelector('#side header') || document.querySelector('#side') || document.body || document.documentElement || document;
				if (root && root.nodeType) {
					toolbarNarrowed = !!document.querySelector('#side header');
					try {
						toolbarObserver.disconnect();
						toolbarObserver.observe(root, { childList: true, subtree: true });
					} catch (e) {}
				}
			}
			watchToolbarRoot();
			document.addEventListener('visibilitychange', function() {
				if (document.hidden) toolbarObserver.disconnect();
				else { watchToolbarRoot(); ensureSettingsEntryPoints(); }
			});
			document.addEventListener('DOMContentLoaded', watchToolbarRoot, { once: true });

			// --- Minimalist WhatsApp Control Center Modal ---
			window.showSettingsModal = function() {
				if (document.getElementById('wa-settings-overlay')) {
					var ex = document.getElementById('wa-settings-overlay');
					ex.disposeSettings();
					return;
				}

				var isDark = currentTheme === 'system' ?
					(window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches) :
					(currentTheme === 'dark');

				var overlay = document.createElement('div');
				overlay.id = 'wa-settings-overlay';
				overlay.style.cssText = 'position:fixed;inset:0;background:rgba(8,15,19,.68);z-index:9999999;display:flex;align-items:center;justify-content:center;padding:16px;box-sizing:border-box;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",system-ui,sans-serif;';

				var modal = document.createElement('div');
				modal.id = 'wa-settings-container';
				modal.style.cssText = 'width:520px;max-width:96vw;max-height:90vh;border-radius:10px;box-sizing:border-box;display:flex;flex-direction:column;gap:0;overflow-y:auto;padding:0 22px 18px;box-shadow:0 18px 48px rgba(0,0,0,.32);';

				// Header
				var header = document.createElement('div');
				header.id = 'wa-modal-header';
				header.style.cssText = 'display:flex;align-items:center;justify-content:space-between;border-bottom-width:1px;border-bottom-style:solid;padding:18px 0 14px;margin-bottom:2px;';
				header.innerHTML = '' +
					'<div style="display:flex;align-items:center;gap:10px;">' +
					'  <div id="wa-modal-icon-wrap" style="width:10px;height:10px;border-radius:50%;display:flex;align-items:center;justify-content:center;background:#00a884;">' +
					'  </div>' +
					'  <div>' +
					'    <h3 id="wa-modal-title" style="margin:0;font-size:15px;font-weight:600;">WhatsApp Desk</h3>' +
					'    <span id="wa-modal-sub" style="font-size:11px;">Application settings · version __WA_APP_VERSION__</span>' +
					'  </div>' +
					'</div>' +
					'<button id="wa-settings-close-x" style="background:transparent;border:none;cursor:pointer;font-size:18px;line-height:1;padding:4px 8px;border-radius:4px;">✕</button>';
				modal.appendChild(header);
				var commands = document.createElement('div');
				commands.style.cssText = 'padding:12px 0;flex-shrink:0';
				commands.innerHTML = '<input type="search" aria-label="Find a command" placeholder="Find a command · Shift + Cmd/Ctrl + P" style="width:100%;padding:10px 12px;box-sizing:border-box;border:1px solid #8696a080;background:transparent;border-radius:10px;font:inherit;color:inherit">' +
					'<div style="display:grid;gap:4px"></div>';
				commands.className = 'wa-text-primary';
				modal.appendChild(commands);
				var commandInput = commands.firstElementChild;
				var commandList = commands.lastElementChild;
				var actions = [
					['Recent downloads', function() { historyPanel.open = true; search.focus(); }],
					['Open downloads folder', function() { window.openDownloadDirNative(); }],
					['Notification settings', function() { document.getElementById('wa-action-toggle-notifications').focus(); }],
					['Toggle privacy mode', function() { document.getElementById('wa-action-toggle-priv').click(); }],
					['Check for updates', function() { document.getElementById('wa-btn-check-updates-modal').click(); }],
					['Run diagnostics', function() { document.getElementById('wa-btn-run-diagnostics').click(); }]
				];
				function filterCommands() {
					commandList.replaceChildren();
					var query = commandInput.value.trim().toLowerCase();
					actions.forEach(function(action) {
						if (!action[0].toLowerCase().includes(query)) return;
						var button = document.createElement('button');
						button.textContent = action[0];
						button.style.cssText = 'text-align:left;background:#00a88414;color:inherit;border:0;border-radius:6px;padding:9px;cursor:pointer';
						button.onclick = function() {
							commandInput.value = '';
							commandList.replaceChildren();
							action[1]();
						};
						commandList.appendChild(button);
					});
					if (!commandList.childElementCount) commandList.textContent = 'No matching commands';
				}
				commandInput.oninput = commandInput.onfocus = filterCommands;
				commandInput.onkeydown = function(e) {
					if (e.key === 'Enter' && commandList.firstElementChild) {
						e.preventDefault();
						commandList.firstElementChild.click();
					}
				};

				// Section 0: Theme Switcher Segmented Control
				var themeBox = document.createElement('div');
				themeBox.className = 'wa-modal-card';
				themeBox.style.cssText = 'display:flex;align-items:center;justify-content:space-between;padding:14px 0;border-radius:0;border-width:0 0 1px;border-style:solid;gap:16px;';
				themeBox.innerHTML = '' +
					'<div>' +
					'  <strong class="wa-text-primary" style="font-size:12.5px;display:block;">Appearance</strong>' +
					'  <span class="wa-text-muted" style="font-size:11px;">Application interface theme</span>' +
					'</div>' +
					'<div style="display:flex;align-items:center;gap:4px;">' +
					'  <button id="wa-theme-btn-dark" class="wa-theme-btn" style="padding:5px 10px;border-radius:6px;font-size:11.5px;cursor:pointer;border-width:1px;border-style:solid;font-weight:500;">Dark</button>' +
					'  <button id="wa-theme-btn-light" class="wa-theme-btn" style="padding:5px 10px;border-radius:6px;font-size:11.5px;cursor:pointer;border-width:1px;border-style:solid;font-weight:500;">Light</button>' +
					'  <button id="wa-theme-btn-system" class="wa-theme-btn" style="padding:5px 10px;border-radius:6px;font-size:11.5px;cursor:pointer;border-width:1px;border-style:solid;font-weight:500;">System</button>' +
					'</div>';
				modal.setAttribute('role', 'dialog');
				modal.setAttribute('aria-labelledby', 'wa-modal-title');
				header.style.cssText += 'position:sticky;top:0;z-index:2;background:inherit;flex-shrink:0;';
				var connection = header.querySelector('#wa-modal-sub');
				function updateConnection() {
					connection.textContent = 'v__WA_APP_VERSION__ · ' + (navigator.onLine === false ? 'Offline · Waiting for network' :
						window.__waSessionState === 'signed-in' ? 'Signed in' :
						window.__waSessionState === 'signed-out' ? 'Link your phone' : 'Checking session…');
				}
				updateConnection();
				window.addEventListener('offline', updateConnection);
				window.addEventListener('wa-session-change', updateConnection);
				window.addEventListener('online', updateConnection);
				modal.appendChild(themeBox);

				// Section 1: Quick Interactive Controls (2-Column Grid)
				var quickGrid = document.createElement('div');
				quickGrid.style.cssText = 'display:flex;flex-direction:column;';

				if (isMac && window.getCameraPermissionNative && window.getMicrophonePermissionNative) {
					mediaPermissionCard = document.createElement('div');
					mediaPermissionCard.className = 'wa-modal-card';
					mediaPermissionCard.style.cssText = 'border-radius:0;border-width:0 0 1px;border-style:solid;padding:12px 0;display:flex;flex-direction:column;gap:8px;';
					mediaPermissionCard.innerHTML = '' +
						'<div style="display:flex;align-items:center;justify-content:space-between;gap:16px;">' +
						'  <div>' +
						'    <strong class="wa-text-primary" style="font-size:12.5px;display:block;">Camera & Microphone</strong>' +
						'    <span id="wa-media-permission-summary" class="wa-text-muted" style="font-size:11px;display:block;margin-top:2px;">Checking macOS permissions...</span>' +
						'  </div>' +
						'  <div style="display:flex;gap:6px;flex-shrink:0;">' +
						'    <button id="wa-media-permission-settings" class="wa-card-btn" style="padding:4px 8px;border-radius:6px;font-size:11px;font-weight:600;cursor:pointer;border-width:1px;border-style:solid;">System Settings</button>' +
						'    <button id="wa-media-permission-retry" class="wa-card-btn" style="padding:4px 8px;border-radius:6px;font-size:11px;font-weight:600;cursor:pointer;border-width:1px;border-style:solid;">Retry</button>' +
						'  </div>' +
						'</div>' +
						'<div id="wa-media-permission-details" class="wa-text-muted" style="font-size:10.5px;line-height:1.45;"></div>';
					quickGrid.appendChild(mediaPermissionCard);
				}

				// Card 1: Desktop Notifications
				var cardNotifications = document.createElement('div');
				cardNotifications.className = 'wa-modal-card';
				cardNotifications.style.cssText = 'border-radius:0;border-width:0 0 1px;border-style:solid;padding:12px 0;display:flex;align-items:center;justify-content:space-between;gap:16px;';
				cardNotifications.style.display = 'block';
				cardNotifications.innerHTML =
					'<div style="display:flex;align-items:center;gap:10px">' +
					'<strong class="wa-text-primary" style="font-size:14px;flex:1">Desktop Notifications</strong>' +
					'<span id="wa-badge-notifications" style="font-size:12px"></span>' +
					'<button type="button" role="switch" aria-label="Desktop notifications" id="wa-action-toggle-notifications" style="width:38px;height:23px;border:0;border-radius:14px;padding:3px;cursor:pointer"><span style="display:block;background:white;width:17px;height:17px;border-radius:50%"></span></button></div>';
				quickGrid.appendChild(cardNotifications);
				if (window.getNotificationOptionsNative) {
					var controls = document.createElement('div');
					controls.className = 'wa-text-primary';
					controls.style.cssText = 'display:grid;gap:11px;margin-top:10px;font-size:13px';
					controls.innerHTML =
						'<div class="wa-text-muted" id="wa-notice-status" role="status">Checking macOS permission…</div>' +
						'<label><input type="checkbox" disabled style="accent-color:#008069"> Play sound</label>' +
						'<label><input type="checkbox" disabled style="accent-color:#008069"> Show sender and message</label>' +
						'<div style="display:flex;align-items:center;gap:12px"><button type="button" class="wa-card-btn" style="padding:6px 12px;border-radius:8px;cursor:pointer">Test alert</button><span class="wa-text-muted">Active account only</span></div>';
					cardNotifications.appendChild(controls);
					var choices = controls.querySelectorAll('input');
					var testAlert = controls.querySelector('button');
					window.waNotificationStatus = function(status) {
						var line = document.getElementById('wa-notice-status');
						if (line) line.textContent = 'macOS · ' + status;
					};
					function lockChoices(busy) {
						choices.forEach(function(input) { input.disabled = busy; });
					}
					Promise.resolve(window.getNotificationOptionsNative()).then(function(options) {
						choices[0].checked = options.sound;
						choices[1].checked = options.preview;
						lockChoices(false);
					}).catch(function() { window.waNotificationStatus('Settings unavailable'); });
					controls.onchange = async function(event) {
						var input = event.target;
						lockChoices(true);
						try {
							if (!await window.setNotificationOptionsNative(choices[0].checked, choices[1].checked)) throw Error();
						} catch (err) {
							input.checked = !input.checked;
							showFloatingToast('Could not save notification settings');
						} finally { lockChoices(false); }
					};
					testAlert.onclick = function() {
						window.sendNativeNotification('WhatsApp Desk', 'Test notification');
						window.getNotificationOptionsNative();
					};
				}

				// Card 1: Privacy Mode
				var cardPrivacy = document.createElement('div');
				cardPrivacy.className = 'wa-modal-card';
				cardPrivacy.style.cssText = 'border-radius:0;border-width:0 0 1px;border-style:solid;padding:12px 0;display:flex;flex-direction:column;gap:8px;';
				cardPrivacy.innerHTML = '' +
					'<div style="display:flex;align-items:center;justify-content:space-between;gap:16px;">' +
					'  <div style="flex:1;min-width:0;">' +
					'    <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:2px;">' +
					'      <strong class="wa-text-primary" style="font-size:12.5px;">Privacy Mode</strong>' +
					'      <span id="wa-badge-priv" style="font-size:10px;padding:1px 5px;border-radius:4px;font-weight:600;">...</span>' +
					'    </div>' +
					'    <div class="wa-text-muted" style="font-size:11px;">Hide names, previews, timestamps & message text until you turn this off. Hover a chat to reveal its details; reply box stays usable.</div>' +
					'  </div>' +
					'  <div style="display:flex;align-items:center;justify-content:flex-end;gap:12px;min-width:150px;flex-shrink:0;">' +
					'    <span class="wa-text-muted" style="font-size:10px;font-family:monospace;">' + (isMac ? 'Cmd' : 'Ctrl') + '+Shift+P</span>' +
					'    <button id="wa-action-toggle-priv" class="wa-card-btn" style="min-width:78px;padding:4px 10px;border-radius:6px;font-size:11px;font-weight:600;cursor:pointer;border-width:1px;border-style:solid;">Toggle</button>' +
					'  </div>' +
					'</div>' +
					'<label style="display:flex;align-items:center;gap:8px;cursor:pointer;user-select:none;">' +
					'  <input type="checkbox" id="wa-priv-autolock" style="width:14px;height:14px;accent-color:#00a884;cursor:pointer;margin:0;" />' +
					'  <span class="wa-text-muted" style="font-size:11px;">Auto-lock when idle or window loses focus (unblurs on activity)</span>' +
					'</label>' +
					'<label style="display:flex;align-items:center;gap:8px;cursor:pointer;user-select:none;">' +
					'  <input type="checkbox" id="wa-blur-avatars" style="width:14px;height:14px;accent-color:#00a884;cursor:pointer;margin:0;" />' +
					'  <span class="wa-text-muted" style="font-size:11px;">Also blur profile photos (hover to peek)</span>' +
					'</label>';
				quickGrid.appendChild(cardPrivacy);

				// Card 2: Always on Top
				var cardPin = document.createElement('div');
				cardPin.className = 'wa-modal-card';
				cardPin.style.cssText = 'border-radius:0;border-width:0 0 1px;border-style:solid;padding:12px 0;display:flex;align-items:center;justify-content:space-between;gap:16px;';
				cardPin.innerHTML = '' +
					'<div style="flex:1;min-width:0;">' +
					'  <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:2px;">' +
					'    <strong class="wa-text-primary" style="font-size:12.5px;">Always on Top</strong>' +
					'    <span id="wa-badge-pin" style="font-size:10px;padding:1px 5px;border-radius:4px;font-weight:600;">...</span>' +
					'  </div>' +
					'  <div class="wa-text-muted" style="font-size:11px;">Keep window floating above other applications.</div>' +
					'</div>' +
					'<div style="display:flex;align-items:center;justify-content:flex-end;gap:12px;min-width:150px;flex-shrink:0;">' +
					'  <span class="wa-text-muted" style="font-size:10px;font-family:monospace;">' + (isMac ? 'Cmd' : 'Ctrl') + '+Shift+T</span>' +
					'  <button id="wa-action-toggle-pin" class="wa-card-btn" style="min-width:78px;padding:4px 10px;border-radius:6px;font-size:11px;font-weight:600;cursor:pointer;border-width:1px;border-style:solid;">Toggle</button>' +
					'</div>';
				quickGrid.appendChild(cardPin);

				// Card 3: Audio Mute
				var cardMute = document.createElement('div');
				cardMute.className = 'wa-modal-card';
				cardMute.style.cssText = 'border-radius:0;border-width:0 0 1px;border-style:solid;padding:12px 0;display:flex;align-items:center;justify-content:space-between;gap:16px;';
				cardMute.innerHTML = '' +
					'<div style="flex:1;min-width:0;">' +
					'  <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:2px;">' +
					'    <strong class="wa-text-primary" style="font-size:12.5px;">Notification Audio</strong>' +
					'    <span id="wa-badge-mute" style="font-size:10px;padding:1px 5px;border-radius:4px;font-weight:600;">...</span>' +
					'  </div>' +
					'  <div class="wa-text-muted" style="font-size:11px;">Mute all notification sounds and media audio.</div>' +
					'</div>' +
					'<div style="display:flex;align-items:center;justify-content:flex-end;gap:12px;min-width:150px;flex-shrink:0;">' +
					'  <span class="wa-text-muted" style="font-size:10px;font-family:monospace;">' + (isMac ? 'Cmd' : 'Ctrl') + '+Shift+M</span>' +
					'  <button id="wa-action-toggle-mute" class="wa-card-btn" style="min-width:78px;padding:4px 10px;border-radius:6px;font-size:11px;font-weight:600;cursor:pointer;border-width:1px;border-style:solid;">Toggle</button>' +
					'</div>';
				quickGrid.appendChild(cardMute);

				// Card 4: Auto-Start
				var cardAuto = document.createElement('div');
				cardAuto.className = 'wa-modal-card';
				cardAuto.style.cssText = 'border-radius:0;border-width:0 0 1px;border-style:solid;padding:12px 0;display:flex;align-items:center;justify-content:space-between;gap:16px;';
				cardAuto.innerHTML = '' +
					'<div style="flex:1;min-width:0;">' +
					'  <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:2px;">' +
					'    <strong class="wa-text-primary" style="font-size:12.5px;">Launch at Startup</strong>' +
					'    <span id="wa-badge-auto" style="font-size:10px;padding:1px 5px;border-radius:4px;font-weight:600;">...</span>' +
					'  </div>' +
					'  <div class="wa-text-muted" style="font-size:11px;">Automatically start WhatsApp Desk on system login.</div>' +
					'</div>' +
					'<div style="display:flex;align-items:center;justify-content:flex-end;gap:12px;min-width:150px;flex-shrink:0;">' +
					'  <span class="wa-text-muted" style="font-size:10px;font-family:monospace;">' + (isMac ? 'Cmd' : 'Ctrl') + '+Shift+S</span>' +
					'  <button id="wa-action-toggle-auto" class="wa-card-btn" style="min-width:78px;padding:4px 10px;border-radius:6px;font-size:11px;font-weight:600;cursor:pointer;border-width:1px;border-style:solid;">Toggle</button>' +
					'</div>';
				quickGrid.appendChild(cardAuto);

				modal.appendChild(quickGrid);

				// Section 2: Download Folder Settings
				var folderSection = document.createElement('div');
				folderSection.className = 'wa-modal-card';
				folderSection.style.cssText = 'display:flex;flex-direction:column;gap:8px;border-radius:0;border-width:0 0 1px;border-style:solid;padding:14px 0;';
				folderSection.innerHTML = '' +
					'<div style="display:flex;align-items:center;justify-content:space-between;">' +
					'  <strong class="wa-text-primary" style="font-size:12.5px;">Downloads folder</strong>' +
					'  <button id="wa-btn-reset-folder" style="background:transparent;border:none;color:#00a884;font-size:11px;cursor:pointer;padding:2px 4px;">Use default</button>' +
					'</div>' +
					'<div class="wa-text-muted" style="font-size:11px;">Files & media downloaded from chat are permanently saved here:</div>' +
					'<div id="wa-folder-box" style="display:flex;align-items:center;border-width:1px;border-style:solid;border-radius:6px;padding:6px 8px;min-width:0;">' +
					'  <span id="wa-folder-path" style="font-size:11px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;flex:1;font-family:monospace;">Loading...</span>' +
					'</div>' +
					'<div style="display:flex;align-items:center;gap:6px;margin-top:2px;">' +
					'  <button id="wa-btn-change-folder" class="wa-card-btn" style="flex:1;padding:6px 10px;border-radius:6px;font-size:11.5px;font-weight:500;cursor:pointer;border-width:1px;border-style:solid;">Change Folder Location...</button>' +
					'  <button id="wa-btn-open-folder" style="background:#00a884;color:#111b21;border:none;padding:6px 12px;border-radius:6px;font-size:11.5px;font-weight:600;cursor:pointer;">' + (isMac ? 'Open in Finder' : 'Open Folder') + '</button>' +
					'</div>' +
					'<label style="display:flex;align-items:center;gap:8px;cursor:pointer;user-select:none;margin-top:2px;">' +
					'  <input type="checkbox" id="wa-organize-month" style="width:14px;height:14px;accent-color:#00a884;cursor:pointer;margin:0;" />' +
					'  <span class="wa-text-muted" style="font-size:11px;">Organize into monthly subfolders</span>' +
					'</label>';
				modal.appendChild(folderSection);
				var historyPanel = document.createElement('details');
				historyPanel.className = 'wa-text-primary';
				historyPanel.style.cssText = 'padding:12px 0;font-size:13px;flex-shrink:0;';
				historyPanel.innerHTML = '<summary style="cursor:pointer;font-weight:600">Recent downloads</summary>' +
					'<input type="search" placeholder="Search downloads" aria-label="Search recent downloads" style="box-sizing:border-box;width:100%;padding:8px;margin:10px 0;border-radius:8px;background:transparent;color:inherit;border:1px solid #8696a080">' +
					'<div style="max-height:180px;overflow:auto;overscroll-behavior:contain"></div>';
				var search = historyPanel.querySelector('input');
				var results = historyPanel.querySelector('div');
				var historyRevision = 0;
				if (window.clearDownloadHistoryNative) {
					var clearHistory = document.createElement('button');
					clearHistory.textContent = 'Clear history · Keep files';
					clearHistory.className = 'wa-card-btn';
					clearHistory.style.cssText = 'padding:6px 10px;margin-top:8px;border-radius:8px;cursor:pointer;';
					clearHistory.onclick = async function() {
						if (await window.clearDownloadHistoryNative()) {
							recentDownloads.clear();
							historyRows = null;
							renderDownloads();
						} else showFloatingToast('Could not clear download history');
					};
					historyPanel.appendChild(clearHistory);
				}
				var historyRows;
				async function renderDownloads(event) {
					if (event && event.type === 'wa-download-saved') historyRows = null;
					var revision = ++historyRevision;
					results.replaceChildren();
					if (!historyPanel.open) return;
					if (window.isPrivacyModeActive && window.isPrivacyModeActive()) {
						results.textContent = 'Hidden in Privacy Mode';
						return;
					}
					var query = search.value.trim().toLowerCase();
					if (window.listRecentDownloadsNative && !historyRows) {
						var rows = await window.listRecentDownloadsNative();
						if (revision !== historyRevision || !historyPanel.isConnected) return;
						historyRows = rows.map(function(row) { return [row.id, row.name]; });
					}
					(historyRows || Array.from(recentDownloads.entries()).reverse()).forEach(function(entry) {
						if (!entry[1].toLowerCase().includes(query)) return;
						var file = document.createElement('button');
						file.textContent = entry[1];
						file.style.cssText = 'display:block;width:100%;text-align:left;overflow:hidden;white-space:nowrap;text-overflow:ellipsis;background:transparent;color:inherit;border:0;padding:8px;cursor:pointer';
						file.onclick = async function() {
							var open = window.openRecentDownloadNative || window.openFileNative;
							if (!open || !await open(entry[0])) showFloatingToast('Could not open file directly');
						};
						results.appendChild(file);
					});
					if (!results.childElementCount) results.textContent = query ? 'No matching files' : 'No recent downloads';
				}
				search.oninput = historyPanel.ontoggle = renderDownloads;
				window.addEventListener('wa-download-saved', renderDownloads);
				modal.appendChild(historyPanel);

				// Section 3: Maintenance & Update Actions
				var actionsSection = document.createElement('div');
				actionsSection.className = 'wa-modal-card';
				actionsSection.style.cssText = 'display:flex;flex-direction:column;gap:8px;border-radius:0;border-width:0 0 1px;border-style:solid;padding:14px 0;';
				actionsSection.innerHTML = '' +
					'<strong class="wa-text-primary" style="font-size:12.5px;">Maintenance</strong>' +
					'<div style="display:grid;grid-template-columns:1fr 1fr;gap:6px;">' +
					'  <button id="wa-btn-check-updates-modal" class="wa-card-btn" style="padding:6px 8px;border-radius:6px;font-size:11.5px;font-weight:500;cursor:pointer;border-width:1px;border-style:solid;text-align:center;">Check for updates</button>' +
					'  <button id="wa-btn-reload-modal" class="wa-card-btn" style="padding:6px 8px;border-radius:6px;font-size:11.5px;font-weight:500;cursor:pointer;border-width:1px;border-style:solid;text-align:center;">Reload chat</button>' +
					'  <button id="wa-btn-hardref-modal" class="wa-card-btn" style="padding:6px 8px;border-radius:6px;font-size:11.5px;font-weight:500;cursor:pointer;border-width:1px;border-style:solid;text-align:center;">Clear cache</button>' +
					'  <button id="wa-btn-onboard-modal" class="wa-card-btn" style="padding:6px 8px;border-radius:6px;font-size:11.5px;font-weight:500;cursor:pointer;border-width:1px;border-style:solid;text-align:center;">View welcome guide</button>' +
					'</div>' +
					(typeof window.getMemoryModeNative === 'function' ?
						'<label>Memory <select disabled id="wa-memory-mode">' +
						'<option value="balanced">Balanced · trim under memory pressure</option>' +
						'<option value="performance">Performance · trim only when critical</option>' +
						'<option value="saver">Saver · reload after 15 min hidden or minimized when safe</option>' +
						'</select></label>' : '');
				modal.appendChild(actionsSection);

				// Section 3b: Network proxy (#84). Only shown when the native side
				// supports it (Windows; macOS 14+). Applied at engine start, so the
				// panel says a restart is needed instead of pretending it is live.
				if (typeof window.getProxyNative === 'function' && typeof window.setProxyNative === 'function') {
					var proxySection = document.createElement('div');
					proxySection.className = 'wa-modal-card';
					proxySection.id = 'wa-proxy-section';
					proxySection.style.cssText = 'display:none;flex-direction:column;gap:8px;border-radius:0;border-width:0 0 1px;border-style:solid;padding:14px 0;';
					proxySection.innerHTML = '' +
						'<strong class="wa-text-primary" style="font-size:12.5px;">Network proxy</strong>' +
						'<div class="wa-text-muted" style="font-size:11px;">Route WhatsApp through a SOCKS5 or HTTP proxy. Leave empty to connect directly. Applies after restarting WhatsApp Desk.</div>' +
						'<div style="display:flex;gap:6px;align-items:center;">' +
						'  <input id="wa-proxy-input" type="text" spellcheck="false" autocomplete="off" placeholder="socks5://127.0.0.1:1080" style="flex:1;min-width:0;font-size:11.5px;font-family:monospace;padding:6px 8px;border-radius:6px;border:1px solid #3b4a54;background:transparent;color:inherit;outline:none;" />' +
						'  <button id="wa-proxy-save" style="background:#00a884;color:#111b21;border:none;padding:6px 12px;border-radius:6px;font-size:11.5px;font-weight:600;cursor:pointer;">Save</button>' +
						'</div>' +
						'<div id="wa-proxy-status" class="wa-text-muted" aria-live="polite" style="font-size:10.5px;min-height:14px;"></div>';
					modal.appendChild(proxySection);
				}

				// Section 4: Help & local diagnostics. This intentionally performs no
				// network request and never reads chat data; it only validates the
				// small native bridge surface used by the application.
				var helpSection = document.createElement('div');
				helpSection.className = 'wa-modal-card';
				helpSection.style.cssText = 'display:flex;flex-direction:column;gap:8px;border-radius:0;border-width:0 0 1px;border-style:solid;padding:14px 0;';
				helpSection.innerHTML = '' +
					'<div style="display:flex;align-items:center;justify-content:space-between;gap:12px;">' +
					'  <div><strong class="wa-text-primary" style="font-size:12.5px;">Help & diagnostics</strong><div class="wa-text-muted" style="font-size:11px;margin-top:2px;">Check the app surface locally. No chats or files are sent.</div></div>' +
					'  <button id="wa-btn-run-diagnostics" class="wa-card-btn" style="padding:6px 10px;border-radius:6px;font-size:11.5px;font-weight:500;cursor:pointer;border-width:1px;border-style:solid;white-space:nowrap;">Run quick check</button>' +
					'</div>' +
					'<div id="wa-diagnostics-result" class="wa-text-muted" aria-live="polite" style="display:none;font-size:10.5px;line-height:1.45;border-radius:6px;padding:7px 8px;"></div>' +
					'<button id="wa-btn-show-shortcuts" style="align-self:flex-start;background:transparent;border:none;color:#00a884;font-size:11px;cursor:pointer;padding:2px 0;">View keyboard shortcuts</button>' +
					'<div id="wa-shortcuts-list" class="wa-text-muted" style="display:none;font-size:10.5px;line-height:1.65;"></div>';
				modal.appendChild(helpSection);

				// Disclaimer
				var disclaimer = document.createElement('div');
				disclaimer.className = 'wa-text-muted';
				disclaimer.style.cssText = 'font-size:10px;line-height:1.4;border-top-width:1px;border-top-style:solid;padding-top:8px;margin-top:2px;';
				disclaimer.innerHTML = '<strong>WhatsApp Desk</strong> is an independent application and is not affiliated with Meta.';
				modal.appendChild(disclaimer);

				// Footer
				var footer = document.createElement('div');
				footer.style.cssText = 'display:flex;justify-content:space-between;align-items:center;margin-top:2px;';
				footer.innerHTML = '<span class="wa-text-muted" style="font-size:10.5px;">Press <kbd style="padding:1px 3px;border-radius:3px;font-family:monospace;">Esc</kbd> to close</span>';
				var footLeft = document.createElement('div');
				footLeft.style.cssText = 'display:flex;align-items:center;gap:8px;';
				var btnReport = document.createElement('button');
				btnReport.textContent = '🐞 Report issue';
				btnReport.id = 'wa-btn-report';
				btnReport.title = 'Open a pre-filled GitHub issue with recent errors (nothing is sent automatically)';
				btnReport.style.cssText = 'background:transparent;border:none;color:#8696a0;font-size:11px;cursor:pointer;padding:5px 8px;';
				btnReport.onclick = function() {
					closeSettings();
					if (window.reportIssueNow) window.reportIssueNow();
				};
				var btnDone = document.createElement('button');
				btnDone.textContent = 'Done';
				btnDone.id = 'wa-btn-done';
				btnDone.style.cssText = 'padding:5px 16px;border-radius:6px;font-size:11.5px;font-weight:600;cursor:pointer;border-width:1px;border-style:solid;';
				footLeft.appendChild(btnReport);
				footLeft.appendChild(btnDone);
				footer.appendChild(footLeft);
				modal.appendChild(footer);

				overlay.appendChild(modal);
				document.body.appendChild(overlay);
				modal.addEventListener('pointerdown', function(e) { e.stopPropagation(); });
				modal.addEventListener('click', function(e) { e.stopPropagation(); });

				overlay.disposeSettings = closeSettings;
				function closeSettings() {
					window.removeEventListener('offline', updateConnection);
					window.removeEventListener('wa-session-change', updateConnection);
					window.removeEventListener('online', updateConnection);
					window.removeEventListener('wa-download-saved', renderDownloads);
					window.waNotificationStatus = null;
					window.removeEventListener('keydown', onKeyClose);
					window.syncModalTheme = null;
					if (overlay.parentNode) overlay.parentNode.removeChild(overlay);
				}
				function onKeyClose(e) {
					if (e.key === 'Escape') closeSettings();
				}
				window.addEventListener('keydown', onKeyClose);
				btnDone.onclick = closeSettings;
				document.getElementById('wa-settings-close-x').onclick = closeSettings;
				overlay.onclick = function(e) {
					if (e.target === overlay) closeSettings();
				};

				// Styling Synchronizer for Modal (Dark / Light Theme)
				window.syncModalTheme = function(isThemeDark) {
					var bg = isThemeDark ? '#111b21' : '#ffffff';
					var cardBg = bg;
					var border = isThemeDark ? '#2a3942' : '#d1d7db';
					var textPri = isThemeDark ? '#e9edef' : '#111b21';
					var textMut = isThemeDark ? '#8696a0' : '#667781';
					var accent = isThemeDark ? '#00a884' : '#008069';

					modal.style.background = bg;
					modal.style.border = '1px solid ' + border;
					header.style.borderBottomColor = border;
					document.getElementById('wa-modal-title').style.color = textPri;
					document.getElementById('wa-modal-sub').style.color = textMut;
					document.getElementById('wa-modal-icon-wrap').style.background = accent;
					document.getElementById('wa-modal-icon-wrap').style.color = accent;
					document.getElementById('wa-settings-close-x').style.color = textMut;

					document.querySelectorAll('.wa-modal-card').forEach(function(el) {
						el.style.background = cardBg;
						el.style.borderColor = border;
					});
					document.querySelectorAll('.wa-text-primary').forEach(function(el) {
						el.style.color = textPri;
					});
					document.querySelectorAll('.wa-text-muted').forEach(function(el) {
						el.style.color = textMut;
					});

					var fBox = document.getElementById('wa-folder-box');
					if (fBox) {
						fBox.style.background = isThemeDark ? '#111b21' : '#ffffff';
						fBox.style.borderColor = border;
					}
					var fPath = document.getElementById('wa-folder-path');
					if (fPath) fPath.style.color = textMut;

					var btnOpen = document.getElementById('wa-btn-open-folder');
					if (btnOpen) {
						btnOpen.style.background = accent;
						btnOpen.style.color = isThemeDark ? '#111b21' : '#ffffff';
					}

					document.querySelectorAll('.wa-card-btn').forEach(function(el) {
						el.style.background = isThemeDark ? '#111b21' : '#ffffff';
						el.style.borderColor = border;
						el.style.color = textPri;
					});

					btnDone.style.background = isThemeDark ? '#202c33' : '#e9edef';
					btnDone.style.borderColor = border;
					btnDone.style.color = textPri;

					// Theme segment buttons
					['dark', 'light', 'system'].forEach(function(mode) {
						var tBtn = document.getElementById('wa-theme-btn-' + mode);
						if (tBtn) {
							var active = (currentTheme === mode);
							tBtn.style.background = active ? accent : (isThemeDark ? '#111b21' : '#ffffff');
							tBtn.style.color = active ? (isThemeDark ? '#111b21' : '#ffffff') : textPri;
							tBtn.style.borderColor = active ? accent : border;
						}
					});
				};

				// Synchronize Toggle Badges & Button States
				function updateBadges() {
					var isThemeDark = currentTheme === 'system' ?
						(window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches) :
						(currentTheme === 'dark');
					var accent = isThemeDark ? '#00a884' : '#008069';

					renderDownloads();
					var privActive = window.isPrivacyModeActive ? window.isPrivacyModeActive() : false;
					var notificationActive = window.isNotificationsEnabled ? window.isNotificationsEnabled() : true;
					var badgeNotifications = document.getElementById('wa-badge-notifications');
					var btnNotifications = document.getElementById('wa-action-toggle-notifications');
					if (badgeNotifications && btnNotifications) {
						badgeNotifications.textContent = notificationActive ? 'On' : 'Off';
						badgeNotifications.style.color = notificationActive ? accent : '#8696a0';
						btnNotifications.setAttribute('aria-checked', String(notificationActive));
						btnNotifications.style.background = notificationActive ? accent : '#78858c';
						btnNotifications.firstElementChild.style.transform = notificationActive ? 'translateX(15px)' : '';
						if (testAlert) testAlert.disabled = !notificationActive;
					}
					var badgePriv = document.getElementById('wa-badge-priv');
					var btnPriv = document.getElementById('wa-action-toggle-priv');
					if (badgePriv && btnPriv) {
						badgePriv.textContent = privActive ? 'Enabled' : 'Disabled';
						badgePriv.style.background = privActive ? (isThemeDark ? 'rgba(0,168,132,0.15)' : 'rgba(0,128,105,0.15)') : 'transparent';
						badgePriv.style.color = privActive ? accent : '#8696a0';
						btnPriv.textContent = privActive ? 'Disable' : 'Enable';
					}

					var pinActive = window.isAlwaysOnTopActive ? window.isAlwaysOnTopActive() : false;
					var badgePin = document.getElementById('wa-badge-pin');
					var btnPin = document.getElementById('wa-action-toggle-pin');
					if (badgePin && btnPin) {
						badgePin.textContent = pinActive ? 'Pinned' : 'Unpinned';
						badgePin.style.background = pinActive ? (isThemeDark ? 'rgba(0,168,132,0.15)' : 'rgba(0,128,105,0.15)') : 'transparent';
						badgePin.style.color = pinActive ? accent : '#8696a0';
						btnPin.textContent = pinActive ? 'Unpin' : 'Pin';
					}

					var muteActive = window.isAudioMuted ? window.isAudioMuted() : false;
					var badgeMute = document.getElementById('wa-badge-mute');
					var btnMute = document.getElementById('wa-action-toggle-mute');
					if (badgeMute && btnMute) {
						badgeMute.textContent = muteActive ? 'Muted' : 'Unmuted';
						badgeMute.style.background = muteActive ? 'rgba(234,0,56,0.15)' : 'transparent';
						badgeMute.style.color = muteActive ? '#ff5252' : accent;
						btnMute.textContent = muteActive ? 'Unmute' : 'Mute';
					}

					var autoActive = window.isAutoStartActive ? window.isAutoStartActive() : false;
					var badgeAuto = document.getElementById('wa-badge-auto');
					var btnAuto = document.getElementById('wa-action-toggle-auto');
					if (badgeAuto && btnAuto) {
						badgeAuto.textContent = autoActive ? 'Enabled' : 'Disabled';
						badgeAuto.style.background = autoActive ? (isThemeDark ? 'rgba(0,168,132,0.15)' : 'rgba(0,128,105,0.15)') : 'transparent';
						badgeAuto.style.color = autoActive ? accent : '#8696a0';
						btnAuto.textContent = autoActive ? 'Disable' : 'Enable';
					}

					window.syncModalTheme(isThemeDark);
				}
				function mediaPermissionText(status) {
					if (status === 'authorized') return 'Allowed';
					if (status === 'denied') return 'Blocked';
					if (status === 'restricted') return 'Restricted';
					return 'Not requested';
				}

				function refreshMediaPermissions() {
					if (!mediaPermissionCard) return Promise.resolve();
					var summary = document.getElementById('wa-media-permission-summary');
					var details = document.getElementById('wa-media-permission-details');
					return Promise.all([
						Promise.resolve(window.getCameraPermissionNative()).catch(function() { return 'unknown'; }),
						Promise.resolve(window.getMicrophonePermissionNative()).catch(function() { return 'unknown'; })
					]).then(function(statuses) {
						var camera = statuses[0];
						var microphone = statuses[1];
						var blocked = camera === 'denied' || camera === 'restricted' || microphone === 'denied' || microphone === 'restricted';
						if (summary) summary.textContent = 'Camera: ' + mediaPermissionText(camera) + ' · Microphone: ' + mediaPermissionText(microphone);
						if (details) details.textContent = blocked ?
							'Permission is blocked by macOS. Open System Settings → Privacy & Security → Camera/Microphone, enable WhatsApp Desk, then click Retry.' :
							'WhatsApp Desk needs these permissions for calls and voice messages. If macOS asks, allow access and click Retry.';
					});
				}

				if (mediaPermissionCard) {
					document.getElementById('wa-media-permission-settings').onclick = function() {
						if (window.openMediaPrivacySettingsNative) window.openMediaPrivacySettingsNative('camera');
					};
					document.getElementById('wa-media-permission-retry').onclick = function() {
						var retry = document.getElementById('wa-media-permission-retry');
						if (retry) { retry.disabled = true; retry.textContent = 'Checking...'; }
						var request = navigator.mediaDevices && navigator.mediaDevices.getUserMedia ?
							navigator.mediaDevices.getUserMedia({ audio: true, video: true }).then(function(stream) {
								stream.getTracks().forEach(function(track) { track.stop(); });
							}).catch(function() {}) : Promise.resolve();
						request.then(refreshMediaPermissions).then(function() {
							if (retry) { retry.disabled = false; retry.textContent = 'Retry'; }
						});
					};
					refreshMediaPermissions();
				}

				document.getElementById('wa-action-toggle-notifications').onclick = function() {
					if (window.setNotificationsEnabled) {
						window.setNotificationsEnabled(!window.isNotificationsEnabled()).then(function() {
							updateBadges();
							showFloatingToast(window.isNotificationsEnabled() ? '🔔 Desktop notifications enabled' : '🔕 Desktop notifications disabled');
						});
					}
				};
				if (window.refreshNotificationsEnabled) {
					window.refreshNotificationsEnabled().then(function() { updateBadges(); });
				}
				updateBadges();
				if (window.refreshAutoStartState) {
					window.refreshAutoStartState().then(function() { updateBadges(); });
				}

				// Hook Theme Segmented Control
				document.getElementById('wa-theme-btn-dark').onclick = function() {
					window.setAppTheme('dark');
					updateBadges();
				};
				document.getElementById('wa-theme-btn-light').onclick = function() {
					window.setAppTheme('light');
					updateBadges();
				};
				document.getElementById('wa-theme-btn-system').onclick = function() {
					window.setAppTheme('system');
					updateBadges();
				};

				// Hook Click Actions
				document.getElementById('wa-action-toggle-priv').onclick = function() {
					if (window.togglePrivacyMode) window.togglePrivacyMode();
					updateBadges();
				};
				var autoLockBox = document.getElementById('wa-priv-autolock');
				if (autoLockBox) {
					autoLockBox.checked = !!(window.isPrivacyAutoLock && window.isPrivacyAutoLock());
					autoLockBox.onchange = function() {
						if (window.setPrivacyAutoLock) window.setPrivacyAutoLock(autoLockBox.checked);
						showFloatingToast(autoLockBox.checked ?
							'🔒 Privacy auto-lock: on (blurs after 60s idle)' :
							'🔓 Privacy auto-lock: off');
					};
				}
				var avatarBox = document.getElementById('wa-blur-avatars');
				if (avatarBox) {
					avatarBox.checked = !!(window.isBlurAvatars && window.isBlurAvatars());
					avatarBox.onchange = function() {
						if (window.setBlurAvatars) window.setBlurAvatars(avatarBox.checked);
						showFloatingToast(avatarBox.checked ?
							'🙈 Profile photos: blurred (hover to peek)' :
							'🙉 Profile photos: visible');
					};
				}
				var proxySectionEl = document.getElementById('wa-proxy-section');
				if (proxySectionEl) {
					var proxyInput = document.getElementById('wa-proxy-input');
					var proxyStatus = document.getElementById('wa-proxy-status');
					var proxySaved = '';
					Promise.resolve(window.getProxyNative()).then(function(info) {
						info = info || {};
						if (!info.supported) return; // e.g. macOS 13: keep hidden
						proxySaved = String(info.proxy || '');
						proxyInput.value = proxySaved;
						if (info.failed && proxySaved) {
							// Saved, but the engine could not install it: say so
							// rather than claim a proxy that is not in use.
							proxyStatus.style.color = '#f15c6d';
							proxyStatus.textContent = 'This proxy could not be applied. WhatsApp is connected directly.';
						} else {
							proxyStatus.textContent = proxySaved ? 'Active: ' + proxySaved : 'Not using a proxy.';
						}
						proxySectionEl.style.display = 'flex';
					}).catch(function() {});
					var saveProxy = function() {
						Promise.resolve(window.setProxyNative(proxyInput.value)).then(function(res) {
							res = res || {};
							if (res.error) {
								proxyStatus.style.color = '#f15c6d';
								proxyStatus.textContent = res.error;
								return;
							}
							proxyStatus.style.color = '';
							proxySaved = String(res.proxy || '');
							proxyInput.value = proxySaved;
							proxyStatus.textContent = res.restart
								? (proxySaved ? 'Saved. Restart WhatsApp Desk to connect through ' + proxySaved + '.' : 'Proxy removed. Restart WhatsApp Desk to connect directly.')
								: (proxySaved ? 'Active: ' + proxySaved : 'Not using a proxy.');
						}).catch(function() {
							proxyStatus.style.color = '#f15c6d';
							proxyStatus.textContent = 'Could not save the proxy setting.';
						});
					};
					document.getElementById('wa-proxy-save').onclick = saveProxy;
					proxyInput.onkeydown = function(e) { if (e.key === 'Enter') { e.preventDefault(); saveProxy(); } };
				}
				var modeBox = document.getElementById('wa-memory-mode');
				if (modeBox) {
					function displayMode(mode) {
						modeBox.value = mode;
						modeBox.disabled = false;
					}
					window.getMemoryModeNative().then(displayMode).catch(function() { showFloatingToast('Could not read memory mode'); });
					modeBox.onchange = function() {
						var requested = modeBox.value;
						modeBox.disabled = true;
						window.setMemoryModeNative(requested).then(function(saved) {
							displayMode(saved);
							if (saved !== requested) showFloatingToast('Memory mode was not saved');
						}).catch(function() { modeBox.disabled = false; showFloatingToast('Could not save memory mode'); });
					};
				}
				document.getElementById('wa-action-toggle-pin').onclick = function() {
					if (window.toggleAlwaysOnTop) {
						window.toggleAlwaysOnTop().then(function() { updateBadges(); });
					}
				};
				document.getElementById('wa-action-toggle-mute').onclick = function() {
					if (window.toggleMuteAudio) window.toggleMuteAudio();
					updateBadges();
				};
				document.getElementById('wa-action-toggle-auto').onclick = function() {
					if (window.toggleAutoStart) {
						window.toggleAutoStart().then(function() { updateBadges(); });
					}
				};

				document.getElementById('wa-btn-check-updates-modal').onclick = function() {
					closeSettings();
					if (window.triggerCheckForUpdate) window.triggerCheckForUpdate();
				};
				document.getElementById('wa-btn-reload-modal').onclick = function() {
					if (window.reloadWhatsApp) window.reloadWhatsApp();
				};
				document.getElementById('wa-btn-hardref-modal').onclick = function() {
					if (window.hardRefreshWhatsApp) window.hardRefreshWhatsApp();
				};
				document.getElementById('wa-btn-onboard-modal').onclick = function() {
					closeSettings();
					if (window.showOnboardingModal) window.showOnboardingModal();
				};

				var shortcutsBtn = document.getElementById('wa-btn-show-shortcuts');
				var shortcutsList = document.getElementById('wa-shortcuts-list');
				if (shortcutsBtn && shortcutsList) {
					var modifier = isMac ? 'Cmd' : 'Ctrl';
					shortcutsList.innerHTML =
						'<div><strong class="wa-text-primary">' + modifier + '+,</strong> &mdash; Settings &amp; Controls</div>' +
						'<div><strong class="wa-text-primary">' + modifier + '+Shift+O</strong> &mdash; Message a phone number</div>' +
						'<div><strong class="wa-text-primary">' + modifier + '+Shift+D</strong> &mdash; Open downloads folder</div>' +
						'<div><strong class="wa-text-primary">' + modifier + '+Shift+U</strong> &mdash; Check for updates</div>' +
						'<div><strong class="wa-text-primary">' + modifier + '+Shift+P / T / M / S</strong> &mdash; Privacy / on top / mute / startup</div>' +
						'<div><strong class="wa-text-primary">Esc</strong> &mdash; Close this window</div>';
					shortcutsBtn.onclick = function() {
						var open = shortcutsList.style.display !== 'none';
						shortcutsList.style.display = open ? 'none' : 'block';
						shortcutsBtn.textContent = open ? 'View keyboard shortcuts' : 'Hide keyboard shortcuts';
					};
				}

				var diagnosticsBtn = document.getElementById('wa-btn-run-diagnostics');
				var diagnosticsResult = document.getElementById('wa-diagnostics-result');
				if (diagnosticsBtn && diagnosticsResult) {
					diagnosticsBtn.onclick = function() {
						var checks = [];
					var requiredBindings = ['getDownloadDirNative', 'openDownloadDirNative', 'checkForUpdateNative', 'checkFileExistsNative'];
						var missing = requiredBindings.filter(function(name) { return typeof window[name] !== 'function'; });
						checks.push(missing.length ? 'Native bridge: unavailable (' + missing.join(', ') + ')' : 'Native bridge: ready');
						checks.push(navigator.onLine === false ? 'Network: offline (chat may not refresh)' : 'Network: available');
						try {
							var key = 'wa-desk-diagnostic-probe';
							localStorage.setItem(key, '1');
							localStorage.removeItem(key);
							checks.push('Local settings storage: ready');
						} catch (e) { checks.push('Local settings storage: unavailable (preferences will not persist)'); }
						var healthy = !missing.length && navigator.onLine !== false;
						diagnosticsResult.style.display = 'block';
						diagnosticsResult.style.background = healthy ? 'rgba(0,168,132,.10)' : 'rgba(234,0,56,.10)';
						diagnosticsResult.innerHTML = '<strong class="wa-text-primary">' + (healthy ? 'Quick check complete' : 'Attention needed') + '</strong><br>' + checks.map(function(line) { return '• ' + line; }).join('<br>');
					};
				}

				// Populate current download dir
				var pathLabel = document.getElementById('wa-folder-path');
				if (window.getDownloadDirNative) {
					window.getDownloadDirNative().then(function(dir) {
						if (pathLabel) pathLabel.textContent = dir;
					});
				}

				// Change folder action
				document.getElementById('wa-btn-change-folder').onclick = function() {
					if (window.chooseDownloadDirNative) {
						window.chooseDownloadDirNative().then(function(newDir) {
							if (newDir && pathLabel) {
								pathLabel.textContent = newDir;
								showFloatingToast('📁 Downloads folder updated!');
							}
						});
					}
				};

				// Open folder action
				document.getElementById('wa-btn-open-folder').onclick = function() {
					if (window.openDownloadDirNative) {
						window.openDownloadDirNative();
						showFloatingToast('📁 Opening folder in file manager...');
					}
				};

				// Reset folder action
				document.getElementById('wa-btn-reset-folder').onclick = function() {
					if (window.resetDownloadDirNative) {
						window.resetDownloadDirNative().then(function(defDir) {
							if (pathLabel) pathLabel.textContent = defDir;
							showFloatingToast('📁 Downloads folder reset to default.');
						});
					}
				};

				var organizeBox = document.getElementById('wa-organize-month');
				if (organizeBox) {
					if (window.getOrganizeByMonthNative) {
						window.getOrganizeByMonthNative().then(function(on) {
							organizeBox.checked = !!on;
						}).catch(function() {});
					}
					organizeBox.onchange = function() {
						if (!window.setOrganizeByMonthNative) return;
						window.setOrganizeByMonthNative(organizeBox.checked).then(function(applied) {
							showFloatingToast(applied ?
								'🗂️ Downloads will be organized into monthly folders.' :
								'🗂️ Downloads save directly to the folder again.');
						}).catch(function() {});
					};
				}
			};

		});

		} catch (waInitError) {
			// A module above failed (an engine API difference, denied
			// storage, ...). Record it and keep going: everything below
			// must still be installed.
			waNoteRecoverable('init-body', waInitError);
		}

		// Escape must close the active WhatsApp chat without invoking macOS's
		// default fullscreen exit behavior. When no chat is active, keep the
		// window fullscreen as well while allowing WhatsApp to handle its own UI.
		// Native/app-owned overlays keep their existing Escape handlers and are
		// deliberately excluded here.
		waRunModule('escape-chat', function() {
			if (__WA_GOOS !== 'darwin') return;
			function nativeOverlayOpen() {
				return !!document.querySelector('#wa-settings-overlay, #wa-doc-modal-overlay, #wa-onboarding-overlay, #wa-recovery-overlay, [data-testid="media-viewer"]');
			}
			function activeChatHeader() {
				var main = document.getElementById('main');
				return main && main.querySelector('header');
			}
			function closeChatFromEscape() {
				if (nativeOverlayOpen()) return false;
				var header = activeChatHeader();
				if (!header) return false;
				var back = header.querySelector([
					'button[data-testid="back"]', '[data-testid="back"]',
					'[data-icon="back"]', 'button[aria-label*="Back" i]',
					'[role="button"][aria-label*="Back" i]',
					'button[aria-label*="Kembali" i]',
					'[role="button"][aria-label*="Kembali" i]',
					'button[title*="Back" i]'
				].join(','));
				if (back) {
					var control = back.closest && back.closest('button, [role="button"]');
					(control || back).click();
					return true;
				}
				return false;
			}
			window.addEventListener('keydown', function(e) {
				if (e.key !== 'Escape' || !e.isTrusted || nativeOverlayOpen()) return;
				e.preventDefault();
				if (closeChatFromEscape()) e.stopImmediatePropagation();
			}, true);
		});

		// --- Core shortcuts (self-contained) ------------------------------
		// Registered outside the modules above on purpose. The Settings button
		// and Cmd/Ctrl+, used to disappear together on Windows because a single
		// exception in an earlier module aborted the rest of the injected
		// script. The controls the user needs to RECOVER from such a state must
		// not depend on the modules that can break.
		waRunModule('core-shortcuts', function() {
			// Cmd/Ctrl+, opens Settings; Cmd/Ctrl+Shift+D opens the downloads
			// folder. Both are also reachable from the Control Center itself.
			window.addEventListener('keydown', function(e) {
				if (!(e.metaKey || e.ctrlKey) || !e.shiftKey || e.altKey || e.code !== 'KeyP' || e.repeat) return;
				e.preventDefault();
				e.stopImmediatePropagation();
				if (!document.getElementById('wa-settings-overlay')) window.showSettingsModal();
				var input = document.querySelector('#wa-settings-container input[aria-label="Find a command"]');
				if (input) input.focus();
			}, true);
			function isSettingsChord(e) {
				return (e.metaKey || e.ctrlKey) && !e.shiftKey && !e.altKey &&
					(e.key === ',' || e.key === '<' || e.code === 'Comma');
			}
			window.addEventListener('keydown', function(e) {
				if (isSettingsChord(e)) {
					e.preventDefault();
					e.stopPropagation();
					// Never let a broken Control Center swallow the chord: the
					// shortcut is a recovery path, so it must not throw.
					try {
						if (typeof window.showSettingsModal === 'function') {
							window.showSettingsModal();
						} else if (typeof window.openRecoveryPanel === 'function') {
							window.openRecoveryPanel();
						}
					} catch (err) {
						waNoteRecoverable('shortcut-settings', err);
						if (typeof window.openRecoveryPanel === 'function') {
							window.openRecoveryPanel();
						}
					}
				} else if ((e.metaKey || e.ctrlKey) && e.shiftKey && (e.key === 'd' || e.key === 'D')) {
					e.preventDefault();
					e.stopPropagation();
					try {
						if (typeof window.openDownloadDirNative === 'function') {
							window.openDownloadDirNative();
							if (typeof window.showFloatingToast === 'function') {
								window.showFloatingToast('📁 Opening downloads folder...');
							}
						}
					} catch (err) {
						waNoteRecoverable('shortcut-downloads', err);
					}
				}
			}, true);
		});
		// --- Emergency Settings entry point -------------------------------
		// Guarantees a way into Settings even when the Control Center module
		// above failed to install. Deliberately depends on nothing but the DOM:
		// if the real button exists it defers to it, otherwise it mounts a
		// minimal launcher, and if even the modal is missing the launcher opens
		// a recovery panel with the recorded failures.
		waRunModule('emergency-settings', function() {
			function realEntryPointPresent() {
				return !!document.getElementById('wa-toolbar-settings-btn') ||
					!!document.getElementById('wa-settings-fallback-btn');
			}
			function showRecoveryPanel() {
				var existing = document.getElementById('wa-recovery-overlay');
				if (existing && existing.parentNode) { existing.parentNode.removeChild(existing); return; }
				var fails = (typeof window.__waRecoverable === 'function') ? window.__waRecoverable() : [];
				var overlay = document.createElement('div');
				overlay.id = 'wa-recovery-overlay';
				overlay.style.cssText = 'position:fixed;inset:0;background:rgba(8,15,19,.72);z-index:2147483647;display:flex;align-items:center;justify-content:center;padding:20px;box-sizing:border-box;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",system-ui,sans-serif;';
				var card = document.createElement('div');
				card.style.cssText = 'width:440px;max-width:94vw;max-height:80vh;overflow:auto;background:#111b21;color:#e9edef;border:1px solid rgba(134,150,160,.35);border-radius:10px;padding:18px 20px;box-shadow:0 18px 48px rgba(0,0,0,.4);font-size:12.5px;line-height:1.6;';
				var rows = fails.length
					? fails.map(function(f) { return '<li>' + String(f).replace(/[<>&]/g, '') + '</li>'; }).join('')
					: '<li>No failures recorded.</li>';
				card.innerHTML =
					'<strong style="font-size:14px;">WhatsApp Desk — recovery</strong>' +
					'<p style="opacity:.8;margin:8px 0 10px;">The Settings panel did not load. Recorded problems:</p>' +
					'<ul style="margin:0 0 14px;padding-left:18px;opacity:.9;">' + rows + '</ul>' +
					'<button id="wa-recovery-reload" style="background:#00a884;color:#111b21;border:none;padding:8px 14px;border-radius:6px;font-weight:600;cursor:pointer;">Reload WhatsApp Web</button>';
				overlay.appendChild(card);
				document.body.appendChild(overlay);
				var btn = document.getElementById('wa-recovery-reload');
				if (btn) {
					btn.onclick = function() {
						if (typeof window.reloadWhatsApp === 'function') { window.reloadWhatsApp(); }
						else { window.location.reload(); }
					};
				}
			}
			function openSettings() {
				if (typeof window.showSettingsModal === 'function') {
					try { window.showSettingsModal(); return; } catch (e) { waNoteRecoverable('showSettingsModal', e); }
				}
				showRecoveryPanel();
			}
			window.openRecoveryPanel = showRecoveryPanel;
			// The last-resort launcher must never sit next to a working control:
			// it is a lifeline for the case where the other entry points failed,
			// not an extra gear. So it only mounts while no *visible* entry point
			// exists, and unmounts again as soon as one appears.
			function visibleEntryPointPresent() {
				var ids = ['wa-toolbar-settings-btn', 'wa-settings-fallback-btn'];
				for (var i = 0; i < ids.length; i++) {
					var el = document.getElementById(ids[i]);
					if (!el || el.style.display === 'none') continue;
					var r = el.getBoundingClientRect();
					if (r.width > 0 && r.height > 0) return true;
				}
				return false;
			}
			function mount() {
				var existing = document.getElementById('wa-emergency-settings-btn');
				if (visibleEntryPointPresent()) {
					if (existing && existing.parentNode) existing.parentNode.removeChild(existing);
					return;
				}
				if (existing) return;
				if (!document.body) return;
				var btn = document.createElement('button');
				btn.id = 'wa-emergency-settings-btn';
				btn.type = 'button';
				btn.setAttribute('aria-label', 'Open Settings and Controls');
				// This module has its own scope; compute the modifier locally
				// instead of referencing the outer isMac, which is undefined here
				// and previously threw, preventing the last-resort button mounting.
				var emgIsMac = navigator.platform.toUpperCase().indexOf('MAC') >= 0;
				btn.title = 'Settings & Controls (' + (emgIsMac ? 'Cmd' : 'Ctrl') + ' + ,)';
				btn.innerHTML = '<svg width="21" height="21" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"></circle><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1 0 2.83 2 2 0 0 1-2.83 0l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-2 2 2 2 0 0 1-2-2v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83 0 2 2 0 0 1 0-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1-2-2 2 2 0 0 1 2-2h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 0-2.83 2 2 0 0 1 2.83 0l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 2-2 2 2 0 0 1 2 2v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 0 2 2 0 0 1 0 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 2 2 2 2 0 0 1-2 2h-.09a1.65 1.65 0 0 0-1.51 1z"></path></svg>';
				btn.style.cssText = 'position:fixed;left:14px;bottom:14px;z-index:2147483646;width:38px;height:38px;padding:0;display:inline-flex;align-items:center;justify-content:center;border:1px solid rgba(134,150,160,.45);border-radius:50%;background:#111b21;color:#aebac1;cursor:pointer;box-shadow:0 4px 12px rgba(0,0,0,.3);';
				btn.onclick = function(e) { e.preventDefault(); e.stopPropagation(); openSettings(); };
				document.body.appendChild(btn);
			}
			// The rail fallback announces every mount/hide so this launcher can
			// re-evaluate: it must disappear the moment a real control appears.
			window.__waRecheckEmergencySettings = mount;
			mount();
			document.addEventListener('DOMContentLoaded', mount);
			window.addEventListener('load', mount);
			// The Control Center mounts asynchronously after WhatsApp's own boot.
			setTimeout(mount, 1200);
			setTimeout(mount, 4000);
		});

	` + "\n" + getOnboardingScript() + "\n})();"
	// Single source of truth: every UI version string flows from appVersion
	// (overridable at link time via -ldflags "-X main.appVersion=...").
	return strings.ReplaceAll(script, "__WA_APP_VERSION__", appVersion)
}

type WindowState struct {
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Width     float64 `json:"width"`
	Height    float64 `json:"height"`
	Maximized bool    `json:"maximized,omitempty"`
	// Screens maps a stable display identifier (macOS NSScreenNumber) to the
	// frame the window had on that monitor. Only macOS populates it; other
	// platforms round-trip it unchanged.
	Screens map[string]WindowState `json:"screens,omitempty"`
}

func main() {
	defer func() {
		if r := recover(); r != nil {
			writeCrashReport("main", r)
		}
	}()
	runApp()
}
