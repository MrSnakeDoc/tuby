(() => {
  const dialog = document.querySelector('#backup-dialog');
  if (!dialog) return;

  const fileInput = dialog.querySelector('[data-backup-file]');
  const fileLabel = dialog.querySelector('[data-backup-file-label]');
  const summary = dialog.querySelector('[data-backup-summary]');
  const error = dialog.querySelector('[data-backup-error]');

  document.querySelector('[data-backup-settings-open]')?.addEventListener('click', () => dialog.showModal());
  dialog.querySelector('[data-backup-close]')?.addEventListener('click', () => dialog.close());
  dialog.querySelector('[data-backup-export]')?.addEventListener('click', () => {
    window.tubyShowSuccess?.('Export preview ready. The server download will be connected next.');
  });
  dialog.querySelector('[data-backup-replace]')?.addEventListener('click', () => {
    window.tubyShowSuccess?.('Import preview complete. No library data was changed.');
  });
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
})();
