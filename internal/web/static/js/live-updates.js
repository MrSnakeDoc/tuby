(() => {
  const reconnectDelay = 3000;
  const staleConnectionAfter = 70000;
  const watchdogInterval = 15000;
  let timer;
  let reconnectTimer;
  let source;
  let pending = false;
  let refreshing = false;
  let lastRevision = -1;
  let latestUpdate;
  let lastActivity = Date.now();
  let reloading = false;
  const deletedChannels = new Set();
  const documentBuild = document.querySelector('meta[name="tuby-build"]')?.content ?? '';

  window.tubyBuildHeaders = () => ({'X-Tuby-Build': documentBuild});
  window.tubyReloadIfStale = response => {
    if (response.headers.get('HX-Refresh') === 'true') reloadPage();
    return response;
  };

  document.addEventListener('htmx:configRequest', event => {
    Object.assign(event.detail.headers, window.tubyBuildHeaders());
  });

  const connect = () => {
    clearTimeout(reconnectTimer);
    reconnectTimer = undefined;
    source?.close();
    const connection = new EventSource('/api/events');
    source = connection;
    connection.addEventListener('open', () => connectionOpened(connection));
    connection.addEventListener('heartbeat', () => connectionActive(connection));
    connection.addEventListener('update', event => receiveUpdate(connection, event));
    connection.addEventListener('error', () => connectionFailed(connection));
  };

  const connectionOpened = connection => {
    if (connection !== source) return;
    lastActivity = Date.now();
    clearTimeout(reconnectTimer);
    reconnectTimer = undefined;
  };

  const connectionActive = connection => {
    if (connection === source) lastActivity = Date.now();
  };

  const connectionFailed = connection => {
    if (connection !== source || document.hidden || reloading || reconnectTimer) return;
    reconnectTimer = setTimeout(connect, reconnectDelay);
  };

  const receiveUpdate = (connection, event) => {
    if (connection !== source) return;
    lastActivity = Date.now();
    let update;
    try {
      update = JSON.parse(event.data);
    } catch {
      return;
    }
    if (update.build_id !== documentBuild) {
      reloadPage();
      return;
    }
    if (update.reason === 'sync') {
      lastRevision = update.revision;
    } else {
      if (update.revision <= lastRevision) return;
      lastRevision = update.revision;
    }
    latestUpdate = update;
    if (update.reason === 'channel.deleted') {
      update.channel_ids?.forEach(channelID => deletedChannels.add(channelID));
    }
    if (update.reason === 'backup.imported') {
      if (!document.querySelector('#backup-dialog[data-importing="true"]')) reloadPage();
      return;
    }
    document.dispatchEvent(new CustomEvent('tuby:sse-update', {detail: update}));
    scheduleRefresh();
  };

  const reloadPage = () => {
    if (reloading) return;
    reloading = true;
    clearTimeout(timer);
    clearTimeout(reconnectTimer);
    clearInterval(watchdog);
    source?.close();
    window.location.reload();
  };

  const scheduleRefresh = (delay = 200) => {
    pending = true;
    clearTimeout(timer);
    timer = setTimeout(refresh, delay);
  };

  const refresh = async () => {
    if (!pending || refreshing || document.hidden || document.querySelector('.is-reordering') ||
      document.querySelector('dialog[open]') || document.querySelector('[data-page="chicken-castro"]')) return;
    pending = false;
    refreshing = true;
    const search = document.querySelector('#channel-search')?.value ?? '';
    const scrollY = window.scrollY;
    const update = latestUpdate;
    let failed = false;
    try {
      if (deletedCurrentChannel(update)) {
        await htmx.ajax('GET', '/', {target: '#app', swap: 'innerHTML', push: '/'});
      } else {
        await htmx.ajax('GET', location.pathname, {target: '#app', swap: 'innerHTML'});
      }
      restoreView(search, scrollY);
      deletedChannels.clear();
    } catch {
      failed = true;
      pending = true;
    } finally {
      refreshing = false;
      if (pending) {
        clearTimeout(timer);
        timer = setTimeout(refresh, failed ? 1000 : 200);
      }
    }
  };

  const deletedCurrentChannel = update => {
    if (!location.pathname.startsWith('/channels/')) return false;
    const channelID = location.pathname.slice('/channels/'.length);
    return deletedChannels.has(channelID) ||
      (update?.reason === 'channel.deleted' && update.channel_ids?.includes(channelID));
  };

  const restoreView = (search, scrollY) => {
    const input = document.querySelector('#channel-search');
    if (input && search) {
      input.value = search;
      window.tubyFilterChannels(input);
    }
    window.scrollTo({top: scrollY, behavior: 'instant'});
  };

  const resume = () => {
    if (document.hidden || reloading) return;
    connect();
    scheduleRefresh(0);
  };

  const checkConnection = () => {
    if (document.hidden || reloading || Date.now() - lastActivity <= staleConnectionAfter) return;
    resume();
  };

  document.addEventListener('visibilitychange', () => {
    if (!document.hidden) resume();
  });
  window.addEventListener('pageshow', event => {
    if (event.persisted) resume();
  });
  window.addEventListener('online', resume);
  window.addEventListener('focus', () => scheduleRefresh(0));
  document.addEventListener('tuby:update', () => scheduleRefresh());
  document.addEventListener('tuby:reorder-finished', () => scheduleRefresh(0));
  document.addEventListener('close', refresh, true);

  const watchdog = setInterval(checkConnection, watchdogInterval);
  connect();
})();
