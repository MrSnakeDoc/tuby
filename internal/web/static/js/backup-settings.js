(() => {
  const dialog = document.querySelector('#backup-dialog');
  if (!dialog) return;

  const fileInput = dialog.querySelector('[data-backup-file]');
  const fileLabel = dialog.querySelector('[data-backup-file-label]');
  const summary = dialog.querySelector('[data-backup-summary]');
  const error = dialog.querySelector('[data-backup-error]');
  const replaceButton = dialog.querySelector('[data-backup-replace]');
  const replaceLabel = dialog.querySelector('[data-backup-replace-label]');
  const closeButton = dialog.querySelector('[data-backup-close]');

  document.querySelector('[data-backup-settings-open]')?.addEventListener('click', () => dialog.showModal());
  dialog.querySelector('[data-backup-close]')?.addEventListener('click', () => dialog.close());
  replaceButton?.addEventListener('click', () => importBackup());
  fileInput?.addEventListener('change', () => inspectFile(fileInput.files?.[0]));
  dialog.addEventListener('close', () => resetFile());

  const inspectFile = async file => {
    resetMessage();
    summary.hidden = true;
    if (!file) return resetFile();
    fileLabel.textContent = file.name;

    try {
      const backup = JSON.parse(await file.text());
      validateBackup(backup);
      renderSummary(backup);
    } catch (reason) {
      showError(reason instanceof Error ? reason.message : 'This file is not a valid Tuby backup.');
    }
  };

  const importBackup = async () => {
    const file = fileInput?.files?.[0];
    if (!file || dialog.dataset.busy === 'true') return;
    const confirmed = await window.tubyConfirm?.(
      'This will completely replace your current channels, categories and video states. This action cannot be undone.',
      'Replace library',
    );
    if (!confirmed) return;
    resetMessage();
    setBusy(true);
    try {
      const response = await fetch('/api/backup/import', {
        method: 'POST',
        headers: {'Content-Type': 'application/json', ...window.tubyBuildHeaders?.()},
        body: file,
      });
      window.tubyReloadIfStale?.(response);
      if (!response.ok) {
        showError(await window.tubyFetchErrorMessage?.(response, 'Tuby could not restore this backup.') ??
          'Tuby could not restore this backup.');
        return;
      }
      window.tubyQueueSuccess?.('Backup restored successfully.');
      window.location.reload();
    } catch {
      showError('Tuby could not reach the server. Your current library was not changed.');
    } finally {
      setBusy(false);
    }
  };

  const validateBackup = backup => {
    if (!backup || typeof backup !== 'object' || Array.isArray(backup)) throw new Error('This file is not a valid Tuby backup.');
    if (backup.format !== 'tuby-backup') throw new Error('This JSON file is not a Tuby backup.');
    if (backup.version !== 1) throw new Error(`Unsupported backup version: ${String(backup.version ?? 'missing')}.`);
    if (!Array.isArray(backup.categories)) throw new Error('Invalid backup: categories are missing.');
    if (!Array.isArray(backup.preserved_videos)) throw new Error('Invalid backup: preserved videos are missing.');
    if (!Array.isArray(backup.reconciliation)) throw new Error('Invalid backup: reconciliation state is missing.');
    if (!backup.categories.every(category => category && typeof category.name === 'string' && Array.isArray(category.channels))) {
      throw new Error('Invalid backup: a category or its channels are malformed.');
    }
    if (!backup.reconciliation.every(value => value && typeof value.channel_youtube_id === 'string' &&
      Array.isArray(value.seen_videos))) {
      throw new Error('Invalid backup: a reconciliation entry is malformed.');
    }
  };

  const renderSummary = backup => {
    const channelCount = backup.categories.reduce((total, category) => total + category.channels.length, 0);
    const seenCount = backup.reconciliation.reduce((total, value) => total + value.seen_videos.length, 0);
    setText('[data-backup-categories]', backup.categories.length);
    setText('[data-backup-channels]', channelCount);
    setText('[data-backup-videos]', backup.preserved_videos.length);
    setText('[data-backup-seen]', seenCount);
    setText('[data-backup-date]', formatDate(backup.exported_at));
    summary.hidden = false;
  };

  const formatDate = value => {
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return 'Unknown export date';
    return new Intl.DateTimeFormat(undefined, {dateStyle: 'medium', timeStyle: 'short'}).format(date);
  };

  const setText = (selector, value) => {
    const element = dialog.querySelector(selector);
    if (element) element.textContent = String(value);
  };

  const showError = message => {
    error.textContent = message;
    error.hidden = false;
  };

  const resetMessage = () => {
    error.textContent = '';
    error.hidden = true;
  };

  const resetFile = () => {
    if (fileInput) fileInput.value = '';
    fileLabel.textContent = 'Choose a backup file';
    summary.hidden = true;
    resetMessage();
  };

  const setBusy = busy => {
    dialog.dataset.busy = String(busy);
    dialog.dataset.importing = String(busy);
    dialog.setAttribute('aria-busy', String(busy));
    replaceButton.disabled = busy;
    closeButton.disabled = busy;
    fileInput.disabled = busy;
    replaceLabel.textContent = busy ? 'Restoring…' : 'Replace library';
  };
})();
