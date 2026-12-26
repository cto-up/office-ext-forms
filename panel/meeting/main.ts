import { connect } from "office-app-sdk";
import { defineParts, OfficeButton, OfficeList } from "office-app-sdk/parts";
import { createApp } from "vue";
import "../src/page.css";
import App from "./App.vue";

defineParts(OfficeButton, OfficeList);
void connect().then((app) => createApp(App, { app }).mount("#app"));
