let returnTarget: HTMLElement | null = null;

export function rememberModalTrigger(event: MouseEvent) {
  const target = event.target instanceof Element ? event.target : null;
  const menu = target?.closest('[role="menu"]');
  returnTarget =
    menu?.parentElement?.querySelector<HTMLElement>(
      '[aria-haspopup="menu"], .nav-menu-trigger, .organizer-menu-trigger'
    ) ??
    target?.closest<HTMLElement>('button, a, input, select') ??
    null;
}

// Keep focus within the topmost dialog and restore the control that opened it.
const dialogs: HTMLElement[] = [];
export function modalFocus(node: HTMLElement) {
  const previous =
    returnTarget ??
    (document.activeElement instanceof HTMLElement
      ? document.activeElement
      : null);
  const controls = () =>
    Array.from(
      node.querySelectorAll<HTMLElement>(
        'button:not(:disabled), a[href], input:not(:disabled), select:not(:disabled), textarea:not(:disabled), summary, [tabindex="0"]'
      )
    ).filter(
      (element) => !element.closest('[hidden], [inert], fieldset:disabled')
    );
  dialogs.push(node);
  node.tabIndex = -1;
  const focusFirst = () => (controls()[0] ?? node).focus();
  queueMicrotask(() => {
    if (node.isConnected && dialogs[dialogs.length - 1] === node) focusFirst();
  });
  function keydown(event: KeyboardEvent) {
    if (dialogs[dialogs.length - 1] !== node || event.key !== 'Tab') return;
    const items = controls();
    const index = items.indexOf(document.activeElement as HTMLElement);
    if (
      index < 0 ||
      (!event.shiftKey && index === items.length - 1) ||
      (event.shiftKey && index === 0)
    ) {
      event.preventDefault();
      (event.shiftKey
        ? (items[items.length - 1] ?? node)
        : (items[0] ?? node)
      ).focus();
    }
  }
  function focusin(event: FocusEvent) {
    if (
      dialogs[dialogs.length - 1] === node &&
      !node.contains(event.target as Node)
    )
      focusFirst();
  }
  document.addEventListener('keydown', keydown, true);
  document.addEventListener('focusin', focusin);
  return {
    destroy() {
      const wasTop = dialogs[dialogs.length - 1] === node;
      dialogs.splice(dialogs.indexOf(node), 1);
      document.removeEventListener('keydown', keydown, true);
      document.removeEventListener('focusin', focusin);
      if (!wasTop) return;
      if (previous?.isConnected) previous.focus();
      else dialogs[dialogs.length - 1]?.focus();
    }
  };
}
