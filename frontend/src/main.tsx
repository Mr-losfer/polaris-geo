import React from 'react';
import ReactDOM from 'react-dom/client';
import App from './App';
import './styles/tokens.css';
import './styles/base.css';
import './styles/buttons.css';
import './styles/forms.css';
import './styles/data.css';
import './styles/feedback.css';
import './styles/overlays.css';
import './styles/charts.css';
import './styles/layout.css';
import './styles/auth.css';
import './styles/pages.css';
import './styles/dashboard.css';
import './styles/content.css';
import './styles/settings.css';
import './styles/submissions.css';

ReactDOM.createRoot(document.getElementById('root') as HTMLElement).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
);
