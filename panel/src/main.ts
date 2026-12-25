import { connect } from "office-app-sdk";
import {
  defineParts,
  OfficeButton,
  OfficeField,
  OfficeList,
  OfficeMenu,
  OfficeToast,
} from "office-app-sdk/parts";
import { createApp } from "vue";
import App from "./App.vue";
import "./page.css";

defineParts(OfficeButton, OfficeField, OfficeList, OfficeMenu, OfficeToast);
void connect().then((app) => createApp(App, { app }).mount("#app"));
