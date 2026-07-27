import { mount } from 'svelte';

import App from './App.svelte';
import './styles.css';

const app = mount(App, {
  target: document.getElementById('app')!
});

if ('serviceWorker' in navigator) {
  window.addEventListener('load', async () => {
    const registrations = await navigator.serviceWorker.getRegistrations();
    await Promise.all(registrations.map((registration) => registration.unregister()));

    const keys = await caches.keys();
    await Promise.all(
      keys.filter((key) => key.startsWith('voidrss-')).map((key) => caches.delete(key))
    );
  });
}

export default app;
