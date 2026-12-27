import { connect } from "office-ext-sdk";
import {
  defineParts,
  OfficeButton,
  OfficeField,
  OfficeList,
  OfficeMenu,
  OfficeToast,
} from "office-ext-sdk/parts";
import { createApp } from "vue";
import App from "./App.vue";
import "./page.css";

defineParts(OfficeButton, OfficeField, OfficeList, OfficeMenu, OfficeToast);
void connect().then((app) => createApp(App, { app }).mount("#app"));
