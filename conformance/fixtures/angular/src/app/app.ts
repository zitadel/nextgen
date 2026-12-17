// zitadel-cli: managed-file v1
import { Component, OnInit } from "@angular/core";
import { ZitadelLogin, ZitadelSession } from "@zitadel/sdk-angular";

@Component({
  selector: "app-root",
  standalone: true,
  imports: [ZitadelLogin, ZitadelSession],
  templateUrl: "./app.html",
})
export class App implements OnInit {
  protected readonly path = window.location.pathname;

  ngOnInit(): void {
    if (this.path === "/") {
      window.location.replace("/login");
    }
  }
}
