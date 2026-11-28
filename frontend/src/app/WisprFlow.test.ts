import { describe, expect, it } from 'vitest';
import { flowLanguageTip, trackInsertion, type Burst } from './WisprFlow';

describe('trackInsertion', () => {
  it('treats a paste or a whole phrase in one event as dictation', () => {
    expect(trackInsertion(null, 'insertFromPaste', 1, 0).dictated).toBe(true);
    expect(trackInsertion(null, 'insertText', 15, 0).dictated).toBe(true);
    expect(trackInsertion(null, 'insertReplacementText', 2, 0).dictated).toBe(true);
  });

  it('treats synthetic typing, far faster than a hand, as dictation', () => {
    let burst: Burst | null = null;
    let dictated = false;
    for (let i = 0; i < 8; i++) {
      ({ burst, dictated } = trackInsertion(burst, 'insertText', 1, i * 5));
    }
    expect(dictated).toBe(true);
  });

  it('does not treat a nurse typing, or deleting, as dictation', () => {
    let burst: Burst | null = null;
    for (let i = 0; i < 20; i++) {
      const seen = trackInsertion(burst, 'insertText', 1, i * 120);
      burst = seen.burst;
      expect(seen.dictated).toBe(false);
    }
    expect(trackInsertion(burst, 'deleteContentBackward', -1, 3000)).toEqual({ burst: null, dictated: false });
  });
});

describe('flowLanguageTip', () => {
  it('follows what Wispr documents and lists, and claims nothing else', () => {
    expect(flowLanguageTip('hi-IN', 'Hindi')).toMatch(/Hinglish/);
    expect(flowLanguageTip('en-IN', 'English')).toMatch(/by itself/);
    expect(flowLanguageTip('ta-IN', 'Tamil')).toMatch(/^Select Tamil in Flow/);
    expect(flowLanguageTip('as-IN', 'Assamese')).toMatch(/^Select Assamese in Flow/);
    expect(flowLanguageTip('kn-IN', 'Kannada')).toMatch(/not in Flow's language list/);
  });
});
