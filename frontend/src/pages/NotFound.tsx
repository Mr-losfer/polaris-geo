import { Link } from 'react-router-dom';
import { Icon } from '../components/Icon';
import { useDocumentTitle } from '../lib/hooks';

export function NotFound() {
  useDocumentTitle('页面不存在');
  return (
    <div className="notfound">
      <div className="notfound-code">404</div>
      <h1>页面不存在</h1>
      <p>你访问的地址可能已变更或被移除，请检查链接后重试。</p>
      <Link to="/" className="btn btn--primary">
        <Icon name="dashboard" size={16} />
        返回概览
      </Link>
    </div>
  );
}
