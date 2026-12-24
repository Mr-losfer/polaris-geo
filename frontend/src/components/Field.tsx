import type { InputHTMLAttributes, ReactNode, SelectHTMLAttributes, TextareaHTMLAttributes } from 'react';

interface FieldProps {
  label?: ReactNode;
  htmlFor?: string;
  hint?: ReactNode;
  error?: ReactNode;
  required?: boolean;
  extra?: ReactNode;
  className?: string;
  children: ReactNode;
}

export function Field({ label, htmlFor, hint, error, required, extra, className = '', children }: FieldProps) {
  return (
    <div className={`field ${className}`}>
      {(label || extra) && (
        <div className="field-label">
          {htmlFor ? (
            <label htmlFor={htmlFor}>
              {label}
              {required && <span className="req" aria-hidden="true">*</span>}
            </label>
          ) : (
            <span>
              {label}
              {required && <span className="req" aria-hidden="true">*</span>}
            </span>
          )}
          {extra}
        </div>
      )}
      {children}
      {error ? (
        <div className="field-error" role="alert">{error}</div>
      ) : hint ? (
        <div className="field-hint">{hint}</div>
      ) : null}
    </div>
  );
}

interface InputProps extends InputHTMLAttributes<HTMLInputElement> {
  invalid?: boolean;
}

export function Input({ invalid, className = '', ...rest }: InputProps) {
  return <input className={`input ${invalid ? 'is-invalid' : ''} ${className}`} {...rest} />;
}

interface TextareaProps extends TextareaHTMLAttributes<HTMLTextAreaElement> {
  invalid?: boolean;
}

export function Textarea({ invalid, className = '', ...rest }: TextareaProps) {
  return <textarea className={`textarea ${invalid ? 'is-invalid' : ''} ${className}`} {...rest} />;
}

interface SelectProps extends SelectHTMLAttributes<HTMLSelectElement> {
  invalid?: boolean;
}

export function Select({ invalid, className = '', children, ...rest }: SelectProps) {
  return (
    <select className={`select ${invalid ? 'is-invalid' : ''} ${className}`} {...rest}>
      {children}
    </select>
  );
}

interface SwitchProps {
  checked: boolean;
  onChange: (checked: boolean) => void;
  disabled?: boolean;
  label?: string;
  id?: string;
}

export function Switch({ checked, onChange, disabled, label, id }: SwitchProps) {
  return (
    <button
      type="button"
      role="switch"
      id={id}
      aria-checked={checked}
      aria-label={label}
      className="switch"
      disabled={disabled}
      onClick={() => onChange(!checked)}
    />
  );
}

interface SwitchRowProps extends SwitchProps {
  title: ReactNode;
  desc?: ReactNode;
}

export function SwitchRow({ title, desc, checked, onChange, disabled, label }: SwitchRowProps) {
  return (
    <div className="switch-row">
      <div>
        <div className="switch-title">{title}</div>
        {desc && <div className="switch-desc">{desc}</div>}
      </div>
      <Switch checked={checked} onChange={onChange} disabled={disabled} label={label || (typeof title === 'string' ? title : '开关')} />
    </div>
  );
}
