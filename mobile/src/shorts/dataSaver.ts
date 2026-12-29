import { requireOptionalNativeModule } from 'expo';

// Our own module, see modules/data-saver: the packages of Expo do not tell about this mode.
const phone = requireOptionalNativeModule<{ isOn: () => boolean }>('DataSaver');

/** The phone saves mobile data, so nothing may be loaded in advance. */
export const isSavingData = () => phone?.isOn() ?? false;
