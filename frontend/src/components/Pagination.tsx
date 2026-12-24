import { formatNumber } from '../lib/format';
import { Button } from './Button';
import { Icon } from './Icon';

interface PaginationProps {
  page: number;
  pageSize: number;
  total: number;
  onChange: (page: number) => void;
  disabled?: boolean;
}

export function Pagination({ page, pageSize, total, onChange, disabled }: PaginationProps) {
  const pages = Math.max(1, Math.ceil(total / Math.max(1, pageSize)));
  const current = Math.min(page, pages);
  return (
    <div className="pagination">
      <div className="pagination-info">
        共 <span className="num">{formatNumber(total)}</span> 条 · 第 {current} / {pages} 页
      </div>
      <div className="pagination-actions">
        <Button
          size="sm"
          variant="secondary"
          disabled={disabled || current <= 1}
          onClick={() => onChange(current - 1)}
          icon={<Icon name="chevron" size={14} className="chev-left" />}
        >
          上一页
        </Button>
        <Button
          size="sm"
          variant="secondary"
          disabled={disabled || current >= pages}
          onClick={() => onChange(current + 1)}
        >
          下一页
          <Icon name="chevron" size={14} className="chev-right" />
        </Button>
      </div>
    </div>
  );
}
