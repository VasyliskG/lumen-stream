import type { Messages } from '../messages.ts';

export const auth: Messages['auth'] = {
  signInTitle: 'Sign in',
  noAccount: (link) => <>No account yet? {link('Create one')}</>,
  registerTitle: 'New account',
  hasAccount: (link) => <>Already have an account? {link('Sign in')}</>,

  email: 'Email',
  password: 'Password',
  passwordHint: (min) => `At least ${min} characters`,
  name: 'Name',
  nameHint: 'Other people will see it under your comments',

  emailRequired: 'Enter your email',
  emailWrong: 'Check the address: it should look like name@example.com',
  emailTaken: 'An account with this email already exists. Sign in to it.',
  emailRefused: 'Check the email address',
  passwordRequired: 'Enter your password',
  passwordShort: (min) => `The password is too short: use at least ${min} characters`,
  passwordLong: (max) => `The password is too long: use at most ${max} characters`,
  passwordRefused: 'This password is too common and easy to guess. Enter another one',
  nameLength: (min, max) => `The name must have from ${min} to ${max} characters`,
  nameRefused: 'This name cannot be used, enter another one',
  wrongCredentials: 'Wrong email or password.',
  blocked: 'An administrator has blocked this account.',

  topicsTitle: 'What are you interested in?',
  topicsLead:
    'Your first feed will be made from these topics. Later it will adapt to what you watch.',
  topicsLimit: (max) => `Choose up to ${max} topics`,
  loadingTopics: 'Loading topics…',
  saveTopics: 'Save topics',
  skip: 'Skip',
};
