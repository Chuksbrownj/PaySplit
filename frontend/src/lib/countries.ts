export interface CountryOption {
  code: string;
  name: string;
  flag: string;
  dialCode: string;
  placeholder: string;
}

export const COUNTRIES: CountryOption[] = [
  { code: 'NG', name: 'Nigeria', flag: '🇳🇬', dialCode: '+234', placeholder: '803 123 4567' },
  { code: 'GH', name: 'Ghana', flag: '🇬🇭', dialCode: '+233', placeholder: '24 123 4567' },
  { code: 'KE', name: 'Kenya', flag: '🇰🇪', dialCode: '+254', placeholder: '712 345 678' },
  { code: 'ZA', name: 'South Africa', flag: '🇿🇦', dialCode: '+27', placeholder: '82 123 4567' },
  { code: 'RW', name: 'Rwanda', flag: '🇷🇼', dialCode: '+250', placeholder: '78 123 4567' },
  { code: 'EG', name: 'Egypt', flag: '🇪🇬', dialCode: '+20', placeholder: '10 1234 5678' },
  { code: 'GB', name: 'United Kingdom', flag: '🇬🇧', dialCode: '+44', placeholder: '7700 900123' },
  { code: 'US', name: 'United States', flag: '🇺🇸', dialCode: '+1', placeholder: '415 555 0100' },
  { code: 'CA', name: 'Canada', flag: '🇨🇦', dialCode: '+1', placeholder: '416 555 0199' },
  { code: 'DE', name: 'Germany', flag: '🇩🇪', dialCode: '+49', placeholder: '151 23456789' },
  { code: 'FR', name: 'France', flag: '🇫🇷', dialCode: '+33', placeholder: '6 12 34 56 78' },
  { code: 'NL', name: 'Netherlands', flag: '🇳🇱', dialCode: '+31', placeholder: '6 12345678' },
  { code: 'IE', name: 'Ireland', flag: '🇮🇪', dialCode: '+353', placeholder: '85 123 4567' },
  { code: 'ES', name: 'Spain', flag: '🇪🇸', dialCode: '+34', placeholder: '612 345 678' },
  { code: 'IT', name: 'Italy', flag: '🇮🇹', dialCode: '+39', placeholder: '312 345 6789' },
  { code: 'AE', name: 'United Arab Emirates', flag: '🇦🇪', dialCode: '+971', placeholder: '50 123 4567' },
  { code: 'AU', name: 'Australia', flag: '🇦🇺', dialCode: '+61', placeholder: '412 345 678' },
  { code: 'IN', name: 'India', flag: '🇮🇳', dialCode: '+91', placeholder: '98765 43210' },
  { code: 'SG', name: 'Singapore', flag: '🇸🇬', dialCode: '+65', placeholder: '8123 4567' },
  { code: 'BR', name: 'Brazil', flag: '🇧🇷', dialCode: '+55', placeholder: '11 91234 5678' },
];

export function getCountryByCode(code: string): CountryOption {
  const upper = (code || 'NG').toUpperCase();
  return COUNTRIES.find((c) => c.code === upper) || COUNTRIES[0];
}

// Strip stored country dial code so the input displays local digits cleanly.
export function extractLocalPhone(fullPhone: string | null | undefined, dialCode: string): string {
  if (!fullPhone) return '';
  const cleaned = fullPhone.replace(/[\s-]/g, '');
  if (cleaned.startsWith(dialCode)) {
    return cleaned.slice(dialCode.length);
  }
  const bareDial = dialCode.replace('+', '');
  if (cleaned.startsWith(bareDial)) {
    return cleaned.slice(bareDial.length);
  }
  if (cleaned.startsWith('0')) {
    return cleaned.slice(1);
  }
  return cleaned;
}

// Combine country dial code with local digits into E.164 format.
export function buildFullPhone(dialCode: string, localInput: string): string {
  let digits = localInput.replace(/[^\d]/g, '');
  const bareDial = dialCode.replace('+', '');
  if (digits.startsWith(bareDial) && digits.length > 10) {
    digits = digits.slice(bareDial.length);
  }
  if (digits.startsWith('0')) {
    digits = digits.slice(1);
  }
  return `${dialCode}${digits}`;
}
