import { render } from 'preact';
import { App } from './App';
import './styles/app.css';

if ('serviceWorker' in navigator) {
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('/sw.js').catch(() => {
      // Service worker registration is best-effort
    });
  });
}

const root = document.getElementById('app');
if (root) {
  render(<App />, root);
}
