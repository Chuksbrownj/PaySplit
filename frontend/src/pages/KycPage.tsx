import React, { useEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { ArrowLeft, Camera, CheckCircle2, Copy, Globe, RefreshCw, ShieldCheck, Upload } from 'lucide-react';
import { AppLayout } from '../components/Layout';
import { AlertBanner, Card, LoadingState, StatusBadge } from '../components/UI';
import { useAuth } from '../context/AuthContext';
import { apiRequest } from '../lib/api';
import { buildFullPhone, COUNTRIES, extractLocalPhone, getCountryByCode } from '../lib/countries';
import { formatNaira } from '../lib/format';
import type { KycOverview, UserProfile } from '../types/api';

export function KycPage() {
  const { user, refreshProfile } = useAuth();
  const [overview, setOverview] = useState<KycOverview | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');

  const [countryCode, setCountryCode] = useState(user?.country_code || 'NG');
  const [localPhone, setLocalPhone] = useState('');
  const [savingProfile, setSavingProfile] = useState(false);
  const [activeStep, setActiveStep] = useState<1 | 2>(() => (user?.phone_number ? 2 : 1));
  const initializedStep = useRef(false);

  const [idType, setIdType] = useState<'NIN' | 'BVN'>('NIN');
  const [ninNumber, setNinNumber] = useState('');
  const [bvnNumber, setBvnNumber] = useState('');
  const [selfieBase64, setSelfieBase64] = useState('');
  const [dob, setDob] = useState('');
  const [address, setAddress] = useState('');
  const [submittingKyc, setSubmittingKyc] = useState(false);
  const [cameraActive, setCameraActive] = useState(false);
  const [cameraUnavailable, setCameraUnavailable] = useState(false);
  const [copied, setCopied] = useState(false);

  const videoRef = useRef<HTMLVideoElement | null>(null);
  const streamRef = useRef<MediaStream | null>(null);

  const selectedCountry = getCountryByCode(countryCode);

  const loadOverview = async () => {
    try {
      const res = await apiRequest<KycOverview>('/api/kyc/status');
      setOverview(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unable to load verification status');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void loadOverview();
    return () => {
      streamRef.current?.getTracks().forEach((t) => t.stop());
    };
  }, []);

  useEffect(() => {
    if (user) {
      const cc = user.country_code || 'NG';
      const country = getCountryByCode(cc);
      setCountryCode(cc);
      setLocalPhone(extractLocalPhone(user.phone_number, country.dialCode));
      if (!initializedStep.current) {
        setActiveStep(user.phone_number || user.kyc_status === 'approved' ? 2 : 1);
        initializedStep.current = true;
      }
    }
  }, [user]);

  const handleSaveProfile = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setSuccess('');
    setSavingProfile(true);
    try {
      const fullPhone = buildFullPhone(selectedCountry.dialCode, localPhone);
      await apiRequest<{ user: UserProfile }>('/api/profile', {
        method: 'PUT',
        body: JSON.stringify({
          country_code: countryCode,
          phone_number: fullPhone,
        }),
      });
      await refreshProfile();
      await loadOverview();
      setActiveStep(2);
      setSuccess('Profile and country details saved.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save profile');
    } finally {
      setSavingProfile(false);
    }
  };

  const startCamera = async () => {
    setError('');
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: 'user' } });
      streamRef.current = stream;
      setCameraUnavailable(false);
      setCameraActive(true);
      setTimeout(() => {
        if (videoRef.current) {
          videoRef.current.srcObject = stream;
        }
      }, 50);
    } catch {
      setCameraUnavailable(true);
      setError('Camera unavailable or permission denied. Allow camera access or use the fallback upload below.');
    }
  };

  const captureSelfie = () => {
    const video = videoRef.current;
    if (!video) return;
    const canvas = document.createElement('canvas');
    canvas.width = video.videoWidth || 480;
    canvas.height = video.videoHeight || 360;
    const ctx = canvas.getContext('2d');
    if (ctx) {
      ctx.drawImage(video, 0, 0, canvas.width, canvas.height);
      setSelfieBase64(canvas.toDataURL('image/jpeg', 0.85));
    }
    streamRef.current?.getTracks().forEach((t) => t.stop());
    setCameraActive(false);
  };

  const handleFileUpload = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    const reader = new FileReader();
    reader.onload = () => {
      if (typeof reader.result === 'string') {
        setSelfieBase64(reader.result);
      }
    };
    reader.readAsDataURL(file);
  };

  const handleSubmitKyc = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setSuccess('');
    setSubmittingKyc(true);
    try {
      const activeIdNumber = idType === 'NIN' ? ninNumber : bvnNumber;
      const res = await apiRequest<KycOverview>('/api/kyc/verify', {
        method: 'POST',
        body: JSON.stringify(
          countryCode === 'NG'
            ? { id_type: idType, id_number: activeIdNumber, selfie_base64: selfieBase64 }
            : { id_type: 'PASSPORT', date_of_birth: dob, address },
        ),
      });
      setOverview(res);
      await refreshProfile();
      if (res.kyc_status === 'approved') {
        setSuccess('Identity verified! Your dedicated salary account is now active.');
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Verification request failed');
    } finally {
      setSubmittingKyc(false);
    }
  };

  const handleSync = async () => {
    setError('');
    setSubmittingKyc(true);
    try {
      const res = await apiRequest<KycOverview>('/api/kyc/sync', { method: 'POST' });
      setOverview(res);
      await refreshProfile();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to refresh verification status');
    } finally {
      setSubmittingKyc(false);
    }
  };

  const handleProvisionRetry = async () => {
    setError('');
    try {
      await apiRequest('/api/salary-account/provision', { method: 'POST' });
      await loadOverview();
      setSuccess('Dedicated salary account provisioned.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Provisioning failed');
    }
  };

  const copyAccountNumber = () => {
    if (!overview?.salary_account) return;
    void navigator.clipboard.writeText(overview.salary_account.virtual_account_number);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  if (loading) {
    return (
      <AppLayout title="Onboarding & KYC Verification">
        <LoadingState message="Loading your verification status..." />
      </AppLayout>
    );
  }

  const isNigeria = countryCode === 'NG';
  const kycStatus = overview?.kyc_status || 'unverified';
  const step1Completed = Boolean(user?.phone_number && user?.country_code && countryCode === user.country_code);
  const showStep2 = kycStatus === 'approved' || (activeStep === 2 && Boolean(user?.phone_number));

  return (
    <AppLayout title="Settings">
      <div className="space-y-6">
        <div className="inline-flex rounded-xl border border-[#E4E4E4] bg-white p-1">
          <Link
            to="/settings"
            className="rounded-lg px-4 py-2 text-sm font-medium text-[#555653] hover:text-[#171918]"
          >
            Profile & Preferences
          </Link>
          <Link
            to="/kyc"
            className="inline-flex items-center gap-1.5 rounded-lg bg-[#EAF6FF] px-4 py-2 text-sm font-semibold text-[#17415D]"
          >
            Verification
            {kycStatus !== 'approved' && (
              <span className="h-2 w-2 rounded-full bg-[#FF9538]" />
            )}
          </Link>
        </div>

        {error && <AlertBanner variant="error" message={error} />}
        {success && <AlertBanner variant="success" message={success} />}

        <Card>
          <div className="flex flex-wrap items-center justify-between gap-4">
            <div>
              <p className="text-xs font-medium uppercase tracking-wide text-[#727A90]">Verification Status</p>
              <div className="mt-1 flex items-center gap-3">
                <h2 className="text-xl font-bold text-[#171918]">Identity & Liveness Check</h2>
                <StatusBadge status={kycStatus} />
              </div>
              <p className="mt-1 text-sm text-[#555653]">
                {kycStatus === 'approved'
                  ? 'All verification checks passed. Full salary splitting and transfer features are unlocked.'
                  : 'Complete your country setup and identity verification to unlock your salary account and automatic transfers.'}
              </p>
            </div>
            {overview?.latest_record && kycStatus !== 'approved' && (
              <button
                type="button"
                onClick={handleSync}
                disabled={submittingKyc}
                className="inline-flex items-center gap-2 rounded-xl border border-[#E4E4E4] bg-white px-4 py-2 text-sm font-medium hover:bg-[#FAF9F6]"
              >
                <RefreshCw className="h-4 w-4" /> Refresh Status
              </button>
            )}
          </div>
          {overview?.latest_record?.rejection_reason && (
            <div className="mt-4">
              <AlertBanner variant="error" title="Verification Attention Needed" message={overview.latest_record.rejection_reason} />
            </div>
          )}
        </Card>

        <div className="max-w-xl">
          {!showStep2 ? (
          <Card>
            <div className="mb-4 flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Globe className="h-5 w-5 text-[#33A7F5]" />
                <h3 className="text-base font-semibold text-[#171918]">Step 1 · Country & Phone</h3>
              </div>
              {step1Completed && (
                <span className="rounded-full bg-[#EEF5F0] px-2.5 py-0.5 text-xs font-semibold text-[#0F9523]">
                  Completed
                </span>
              )}
            </div>
            <form onSubmit={handleSaveProfile} className="space-y-4">
              <div>
                <label htmlFor="kyc-country" className="mb-1 block text-xs font-medium text-[#171918]">
                  Country of residence *
                </label>
                <select
                  id="kyc-country"
                  value={countryCode}
                  onChange={(e) => {
                    const nextCode = e.target.value;
                    setCountryCode(nextCode);
                    if (nextCode === user?.country_code) {
                      setLocalPhone(extractLocalPhone(user.phone_number, getCountryByCode(nextCode).dialCode));
                    } else {
                      setLocalPhone('');
                    }
                  }}
                  className="w-full rounded-xl border border-[#D0D5DD] bg-white px-3.5 py-2.5 text-sm focus:border-[#33A7F5] focus:outline-none"
                >
                  {COUNTRIES.map((c) => (
                    <option key={c.code} value={c.code}>
                      {c.flag} {c.name}
                    </option>
                  ))}
                </select>
              </div>
              <div>
                <label htmlFor="kyc-phone" className="mb-1 block text-xs font-medium text-[#171918]">
                  Phone number *
                </label>
                <div className="flex overflow-hidden rounded-xl border border-[#D0D5DD] focus-within:border-[#33A7F5]">
                  <span className="flex items-center gap-1.5 border-r border-[#E4E4E4] bg-[#FAF9F6] px-3 text-sm font-medium text-[#171918]">
                    <span>{selectedCountry.flag}</span>
                    <span>{selectedCountry.dialCode}</span>
                  </span>
                  <input
                    id="kyc-phone"
                    type="tel"
                    required
                    placeholder={selectedCountry.placeholder}
                    value={localPhone}
                    onChange={(e) => setLocalPhone(e.target.value.replace(/[^\d\s-]/g, ''))}
                    className="w-full px-3.5 py-2.5 text-sm focus:outline-none"
                  />
                </div>
              </div>
              <button
                type="submit"
                disabled={savingProfile}
                className="rounded-xl bg-[#171918] px-5 py-2.5 text-sm font-semibold text-white hover:bg-black disabled:opacity-60"
              >
                {savingProfile ? 'Saving...' : 'Save & Continue'}
              </button>
            </form>
          </Card>
          ) : (
          <Card>
            <div className="mb-4 flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <ShieldCheck className="h-5 w-5 text-[#33A7F5]" />
                <h3 className="text-base font-semibold text-[#171918]">
                  Step 2 · {selectedCountry.flag} {selectedCountry.name} Identity Verification
                </h3>
              </div>
              {kycStatus !== 'approved' && (
                <button
                  type="button"
                  onClick={() => {
                    setError('');
                    setSuccess('');
                    setActiveStep(1);
                  }}
                  className="inline-flex items-center gap-1 rounded-xl border border-[#E4E4E4] bg-white px-3 py-1.5 text-xs font-semibold text-[#555653] hover:bg-[#FAF9F6]"
                >
                  <ArrowLeft className="h-3.5 w-3.5" /> Back
                </button>
              )}
            </div>

            {kycStatus === 'approved' ? (
              <div className="space-y-4">
                <div className="flex items-center gap-2 rounded-xl bg-[#EEF5F0] p-4 text-sm text-[#0F9523]">
                  <CheckCircle2 className="h-5 w-5 shrink-0" />
                  <span>
                    Identity verified ({overview?.latest_record?.id_type || 'ID'} ending in{' '}
                    {overview?.latest_record?.id_last4 || '****'}).
                  </span>
                </div>

                {overview?.salary_account ? (
                  <div className="rounded-2xl border border-[#BAE2FD] bg-[#EAF6FF] p-5">
                    <p className="text-xs font-semibold uppercase tracking-wide text-[#17415D]">
                      Dedicated Salary Collection Account
                    </p>
                    <p className="mt-2 text-2xl font-bold tracking-wider text-[#171918]">
                      {overview.salary_account.virtual_account_number}
                    </p>
                    <p className="mt-1 text-sm text-[#17415D]">
                      {overview.salary_account.virtual_bank_name} · Current Balance:{' '}
                      <strong>{formatNaira(overview.salary_account.balance_kobo)}</strong>
                    </p>
                    <button
                      type="button"
                      onClick={copyAccountNumber}
                      className="mt-3 inline-flex items-center gap-1.5 rounded-xl bg-white px-3.5 py-2 text-xs font-semibold text-[#17415D] shadow-sm hover:bg-slate-50"
                    >
                      <Copy className="h-3.5 w-3.5" /> {copied ? 'Copied!' : 'Copy Account Number'}
                    </button>
                  </div>
                ) : (
                  <button
                    type="button"
                    onClick={handleProvisionRetry}
                    className="rounded-xl bg-[#33A7F5] px-5 py-2.5 text-sm font-semibold text-white hover:bg-[#2393df]"
                  >
                    Provision Dedicated Salary Account
                  </button>
                )}
              </div>
            ) : isNigeria ? (
              <form onSubmit={handleSubmitKyc} className="space-y-4">
                <div>
                  <span className="mb-1.5 block text-xs font-medium text-[#171918]">Select verification method *</span>
                  <div className="grid grid-cols-2 gap-3">
                    {(['NIN', 'BVN'] as const).map((opt) => (
                      <button
                        key={opt}
                        type="button"
                        onClick={() => setIdType(opt)}
                        className={`rounded-xl border px-4 py-2.5 text-sm font-semibold transition ${
                          idType === opt
                            ? 'border-[#33A7F5] bg-[#EAF6FF] text-[#17415D]'
                            : 'border-[#D0D5DD] bg-white text-[#555653]'
                        }`}
                      >
                        {opt}
                      </button>
                    ))}
                  </div>
                </div>
                <div>
                  <label htmlFor={idType === 'NIN' ? 'kyc-nin' : 'kyc-bvn'} className="mb-1 block text-xs font-medium text-[#171918]">
                    11-digit {idType} *
                  </label>
                  {idType === 'NIN' ? (
                    <input
                      key="kyc-nin"
                      id="kyc-nin"
                      name="nin"
                      required
                      maxLength={11}
                      placeholder="70123456789"
                      value={ninNumber}
                      onChange={(e) => setNinNumber(e.target.value.replace(/\D/g, ''))}
                      className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 font-mono text-sm focus:border-[#33A7F5] focus:outline-none"
                    />
                  ) : (
                    <input
                      key="kyc-bvn"
                      id="kyc-bvn"
                      name="bvn"
                      required
                      maxLength={11}
                      placeholder="22222222222"
                      value={bvnNumber}
                      onChange={(e) => setBvnNumber(e.target.value.replace(/\D/g, ''))}
                      className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 font-mono text-sm focus:border-[#33A7F5] focus:outline-none"
                    />
                  )}
                  <p className="mt-1 text-[11px] text-[#727A90]">
                    For your privacy, only the last 4 digits are retained after verification.
                  </p>
                </div>

                <div>
                  <span className="mb-1 block text-xs font-medium text-[#171918]">Live Selfie Check *</span>
                  <p className="mb-2 text-[11px] text-[#727A90]">
                    Position your face clearly in good lighting and allow camera access to verify liveness.
                  </p>
                  <div className="flex flex-wrap gap-2">
                    <button
                      type="button"
                      onClick={startCamera}
                      className="inline-flex items-center gap-1.5 rounded-xl border border-[#D0D5DD] bg-white px-4 py-2 text-xs font-semibold hover:bg-[#FAF9F6]"
                    >
                      <Camera className="h-4 w-4 text-[#33A7F5]" /> {selfieBase64 ? 'Retake Live Selfie' : 'Take Live Selfie'}
                    </button>
                    {cameraUnavailable && (
                      <label className="inline-flex cursor-pointer items-center gap-1.5 rounded-xl border border-[#D0D5DD] bg-white px-3.5 py-2 text-xs font-medium hover:bg-[#FAF9F6]">
                        <Upload className="h-4 w-4" /> Fallback Upload
                        <input type="file" accept="image/*" capture="user" onChange={handleFileUpload} className="sr-only" />
                      </label>
                    )}
                  </div>
                  {cameraActive && (
                    <div className="mt-3 space-y-2">
                      <video ref={videoRef} autoPlay playsInline className="w-full rounded-xl border border-[#E4E4E4]" />
                      <button
                        type="button"
                        onClick={captureSelfie}
                        className="rounded-xl bg-[#33A7F5] px-4 py-2 text-xs font-semibold text-white"
                      >
                        Capture Selfie
                      </button>
                    </div>
                  )}
                  {selfieBase64 && (
                    <img
                      src={selfieBase64}
                      alt="Captured verification selfie preview"
                      className="mt-3 h-28 w-28 rounded-xl border border-[#E4E4E4] object-cover"
                    />
                  )}
                </div>

                <button
                  type="submit"
                  disabled={submittingKyc || !user?.phone_number}
                  className="w-full rounded-xl bg-[#33A7F5] py-2.5 text-sm font-semibold text-white hover:bg-[#2393df] disabled:opacity-60"
                >
                  {submittingKyc ? 'Verifying Identity...' : 'Verify Identity & Liveness'}
                </button>
              </form>
            ) : (
              <form onSubmit={handleSubmitKyc} className="space-y-4">
                <div>
                  <label htmlFor="intl-dob" className="mb-1 block text-xs font-medium text-[#171918]">
                    Date of birth (YYYY-MM-DD)
                  </label>
                  <input
                    id="intl-dob"
                    type="date"
                    value={dob}
                    onChange={(e) => setDob(e.target.value)}
                    className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 text-sm focus:border-[#33A7F5] focus:outline-none"
                  />
                </div>
                <div>
                  <label htmlFor="intl-addr" className="mb-1 block text-xs font-medium text-[#171918]">
                    Residential street address
                  </label>
                  <input
                    id="intl-addr"
                    value={address}
                    onChange={(e) => setAddress(e.target.value)}
                    className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 text-sm focus:border-[#33A7F5] focus:outline-none"
                  />
                </div>
                <button
                  type="submit"
                  disabled={submittingKyc || !user?.phone_number}
                  className="w-full rounded-xl bg-[#33A7F5] py-2.5 text-sm font-semibold text-white hover:bg-[#2393df] disabled:opacity-60"
                >
                  {submittingKyc ? 'Starting Verification Session...' : 'Start Identity & Liveness Check'}
                </button>
                {overview?.latest_record?.hosted_url && (
                  <div className="rounded-xl border border-[#BAE2FD] bg-[#EAF6FF] p-4 text-sm text-[#17415D]">
                    <p className="font-semibold">Verification Session Ready</p>
                    <p className="mt-1 text-xs">Complete document and selfie liveness verification in the secure window, then click Refresh Status.</p>
                    <a
                      href={overview.latest_record.hosted_url}
                      target="_blank"
                      rel="noreferrer"
                      className="mt-3 inline-block rounded-lg bg-[#33A7F5] px-4 py-2 text-xs font-semibold text-white"
                    >
                      Open Verification Window
                    </a>
                  </div>
                )}
              </form>
            )}
          </Card>
          )}
        </div>
      </div>
    </AppLayout>
  );
}
