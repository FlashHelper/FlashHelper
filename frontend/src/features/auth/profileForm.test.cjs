const assert = require('node:assert/strict');
const test = require('node:test');

const { profileUpdate, validateProfileDraft } = require('./profileForm.ts');

const draft = {
  nickname: 'Gấu Trúc Xanh',
  realName: 'Tên đang để riêng tư',
  displayIdentity: 'nickname',
  shareApproximateLocation: false,
};

test('anonymous profile submits Dĩ An and leaves the private name out of the payload', () => {
  assert.equal(validateProfileDraft(draft), null);
  assert.deepEqual(profileUpdate(draft), {
    nickname: draft.nickname,
    display_identity: 'nickname',
    home_campus: 'donghoa',
    share_approximate_location: false,
  });
});

test('real-name display requires explicitly supplied text', () => {
  const withRealName = { ...draft, displayIdentity: 'real_name' };
  assert.ok(validateProfileDraft({ ...withRealName, realName: ' ' }));
  assert.equal(validateProfileDraft(withRealName), null);
  assert.equal(profileUpdate(withRealName).real_name, draft.realName);
});

test('nickname validation follows Unicode character limits', () => {
  assert.ok(validateProfileDraft({ ...draft, nickname: '   ' }));
  assert.ok(validateProfileDraft({ ...draft, nickname: 'a\0b' }));
  assert.equal(validateProfileDraft({ ...draft, nickname: '🐼'.repeat(50) }), null);
  assert.ok(validateProfileDraft({ ...draft, nickname: '🐼'.repeat(51) }));
});
