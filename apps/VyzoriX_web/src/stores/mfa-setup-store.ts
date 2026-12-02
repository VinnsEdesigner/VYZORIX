import { createVyzorStore } from '@/lib/state';

export interface MfaEnrollmentDraft {
  id: string;
  secret: string;
  uri: string;
  expiresAt: number;
}

export type MfaFlowMode = 'setup' | 'regenerate';

export interface MfaSetupState {
  enrollment: MfaEnrollmentDraft | null;
  codes: string[] | null;
  mode: MfaFlowMode;
  setEnrollment: (enrollment: MfaEnrollmentDraft | null) => void;
  setCodes: (codes: string[] | null) => void;
  setMode: (mode: MfaFlowMode) => void;
  clear: () => void;
}

export const useMfaSetupStore = createVyzorStore<MfaSetupState>('MfaSetupStore', (set) => ({
  enrollment: null,
  codes: null,
  mode: 'setup',
  setEnrollment: (enrollment) => set({ enrollment }),
  setCodes: (codes) => set({ codes }),
  setMode: (mode) => set({ mode }),
  clear: () => set({ enrollment: null, codes: null, mode: 'setup' }),
}));
