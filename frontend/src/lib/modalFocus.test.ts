// @vitest-environment jsdom
import { describe, expect, it } from 'vitest';
import { modalFocus, rememberModalTrigger } from './modalFocus';

describe('modal keyboard focus', () => {
  it('wraps focus, skips disabled controls, and restores the opening button', async () => {
    document.body.innerHTML =
      '<button id="trigger">Open</button><div id="dialog"><button id="first">Close</button><input disabled><button id="last">Save</button></div>';
    const trigger = document.querySelector<HTMLButtonElement>('#trigger')!;
    trigger.focus();
    trigger.addEventListener('click', rememberModalTrigger);
    trigger.click();
    const action = modalFocus(document.querySelector<HTMLElement>('#dialog')!);
    await Promise.resolve();
    expect(document.activeElement?.id).toBe('first');
    document.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: 'Tab',
        shiftKey: true,
        cancelable: true
      })
    );
    expect(document.activeElement?.id).toBe('last');
    document.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Tab', cancelable: true })
    );
    expect(document.activeElement?.id).toBe('first');
    action.destroy();
    expect(document.activeElement).toBe(trigger);
    document.body.innerHTML = '';
  });

  it('returns focus to a menu trigger after the menu is removed', async () => {
    document.body.innerHTML =
      '<div><button class="nav-menu-trigger">Menu</button><div role="menu"><button id="edit">Settings</button></div></div><div id="dialog"><button>Close</button></div>';
    const edit = document.querySelector<HTMLButtonElement>('#edit')!;
    edit.addEventListener('click', rememberModalTrigger);
    edit.click();
    document.querySelector('[role="menu"]')!.remove();
    const action = modalFocus(document.querySelector<HTMLElement>('#dialog')!);
    await Promise.resolve();
    action.destroy();
    expect(document.activeElement?.className).toBe('nav-menu-trigger');
    document.body.innerHTML = '';
  });
  it('keeps focus in a confirmation and returns to the underlying dialog', async () => {
    document.body.innerHTML =
      '<button id="open">Open</button><div id="outer"><button id="delete">Unsubscribe</button></div><div id="inner"><button id="cancel">Cancel</button></div>';
    const open = document.querySelector<HTMLButtonElement>('#open')!;
    open.addEventListener('click', rememberModalTrigger);
    open.click();
    const outer = modalFocus(document.querySelector<HTMLElement>('#outer')!);
    await Promise.resolve();
    const remove = document.querySelector<HTMLButtonElement>('#delete')!;
    remove.addEventListener('click', rememberModalTrigger);
    remove.click();
    const inner = modalFocus(document.querySelector<HTMLElement>('#inner')!);
    await Promise.resolve();
    open.focus();
    expect(document.activeElement?.id).toBe('cancel');
    inner.destroy();
    expect(document.activeElement).toBe(remove);
    outer.destroy();
    expect(document.activeElement).toBe(open);
    document.body.innerHTML = '';
  });
});
